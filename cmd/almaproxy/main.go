package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Open-LibraryConnect/almaproxy/pkg/server"
	"github.com/Open-LibraryConnect/go-libraryclient/pkg/libraryclient"
	"github.com/je4/utils/v2/pkg/zLogger"
	"github.com/rs/zerolog"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
)

var configfile = flag.String("config", "", "location of toml configuration file")

func main() {
	flag.Parse()

	// 1. Load application configuration (from file or embedded default)
	conf, err := LoadConfig(*configfile)
	if err != nil {
		log.Fatalf("cannot load configuration: %v", err)
	}

	// 2. Initialize structured logging
	output := zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}
	loggerZero := zerolog.New(output).With().Timestamp().Str("app", "almaproxy").Logger()
	var logger zLogger.ZLogger = &loggerZero

	addr := conf.Addr
	if addr == "" {
		addr = "localhost:5000"
	}
	extAddr := conf.ExtAddr
	if extAddr == "" {
		extAddr = fmt.Sprintf("http://%s", addr)
	}

	// 3. Initialize in-memory Tag Store
	maxTags := conf.MaxTags
	if maxTags <= 0 {
		maxTags = 100
	}
	tagStore := server.NewTagStore(maxTags)

	// 4. Initialize SOAP Server
	srv, err := server.NewServer(server.Config{
		Addr:        addr,
		ExtAddr:     extAddr,
		ClientName:  conf.Name,
		Channels:    conf.Channels,
		DefaultISIL: conf.DefaultISIL,
		DefaultAFI:  conf.DefaultAFI,
		TagStore:    tagStore,
		Logger:      logger,
	})
	if err != nil {
		logger.Fatal().Err(err).Msg("cannot initialize almaproxy soap server")
	}

	// 5. Initialize WSBroker and RFID Client
	brokerCfg := wsbrokerclient.DefaultConfig()
	brokerCfg.Endpoint = conf.WSBroker
	brokerCfg.ClientName = conf.Name
	brokerCfg.AutoReconnect = true
	brokerCfg.Logger = logger

	if conf.ReadLimit > 0 {
		brokerCfg.ReadLimit = conf.ReadLimit
	}
	if len(conf.Channels) > 0 {
		brokerCfg.InitialChannels = conf.Channels
	}
	if conf.ClientTLS.Type != "" || conf.ClientTLS.File != nil || conf.ClientTLS.Vault != nil || conf.ClientTLS.Dev != nil || conf.ClientTLS.Env != nil || conf.ClientTLS.ACME != nil {
		brokerCfg.TLSCertLoader = &conf.ClientTLS
	}

	rfidOpts := []libraryclient.Option{
		libraryclient.WithLogger(logger),
	}
	if conf.DefaultReader != "" {
		rfidOpts = append(rfidOpts, libraryclient.WithDefaultTarget(conf.DefaultReader))
	}

	rfidCli, err := libraryclient.NewFromConfig(brokerCfg, rfidOpts...)
	if err != nil {
		logger.Fatal().Err(err).Msg("cannot initialize rfid client")
	}
	srv.SetRFIDClient(rfidCli)

	// 6. Register event listeners for tag scans and antenna field events
	rfidCli.OnTagRead(func(tag *libraryclient.TagReadEvent) {
		logger.Info().
			Str("channel", tag.Channel).
			Str("source", tag.Source).
			Str("uid", tag.Data.UID).
			Str("itemId", tag.Data.ItemID).
			Str("afi", tag.Data.AFI).
			Msg("NFC/RFID tag scanned")

		var partNo, parts, usageType int
		if tag.Data.PartNo != nil {
			partNo = *tag.Data.PartNo
		}
		if tag.Data.Parts != nil {
			parts = *tag.Data.Parts
		}
		if tag.Data.UsageType != nil {
			usageType = *tag.Data.UsageType
		}

		tagStore.AddOrUpdateTag(&server.TagItem{
			UID:       tag.Data.UID,
			ItemID:    tag.Data.ItemID,
			AFI:       tag.Data.AFI,
			Source:    tag.Source,
			ReaderID:  tag.Data.ReaderID,
			Channel:   tag.Channel,
			PartNo:    partNo,
			Parts:     parts,
			UsageType: usageType,
		})
	})

	rfidCli.OnBarcodeRead(func(barcodeEvt *libraryclient.BarcodeReadEvent) {
		barcodeVal := barcodeEvt.Data.Barcode
		if barcodeVal == "" {
			barcodeVal = barcodeEvt.Data.ItemID
		}
		logger.Info().
			Str("channel", barcodeEvt.Channel).
			Str("source", barcodeEvt.Source).
			Str("barcode", barcodeVal).
			Msg("Barcode scanned via barcode-headless")

		tagStore.AddOrUpdateTag(&server.TagItem{
			UID:      barcodeVal,
			ItemID:   barcodeVal,
			AFI:      conf.DefaultAFI,
			Source:   barcodeEvt.Source,
			ReaderID: barcodeEvt.Data.ReaderID,
			Channel:  barcodeEvt.Channel,
		})
	})

	rfidCli.OnTagsCleared(func(cleared *libraryclient.TagsClearedEvent) {
		logger.Info().
			Str("channel", cleared.Channel).
			Str("source", cleared.Source).
			Msg("RFID antenna field cleared (tags removed)")

		tagStore.ClearTags(cleared.Channel, cleared.Source)
	})

	rfidCli.OnWriteAFIResponse(func(resp *libraryclient.WriteAFIResponse) {
		if resp.Data.IsSuccess() {
			logger.Info().
				Str("afi", resp.Data.AFI).
				Strs("successfulUids", resp.Data.SuccessfulUIDs).
				Str("uid", resp.Data.UID).
				Msg("RFID AFI write confirmed")

			if resp.Data.UID != "" {
				tagStore.SetTagAFI(resp.Data.UID, resp.Data.AFI)
			}
			for _, uid := range resp.Data.SuccessfulUIDs {
				tagStore.SetTagAFI(uid, resp.Data.AFI)
			}
		}
	})

	// 7. Connect to WSBroker in background
	if err := rfidCli.Connect(context.Background()); err != nil {
		logger.Warn().Err(err).Msg("failed to initiate initial connection to wsbroker")
	}
	defer rfidCli.Close()

	// 8. Start Alma TagService HTTP/SOAP Server
	go func() {
		logger.Info().
			Str("addr", addr).
			Str("extAddr", extAddr).
			Strs("channels", conf.Channels).
			Msg("Alma TagService SOAP proxy server listening")

		if err := srv.Start(); err != nil {
			logger.Fatal().Err(err).Msg("server terminated with error")
		}
	}()

	fmt.Println("==================================================")
	fmt.Printf(" Alma SOAP Proxy (almaproxy) Started\n")
	fmt.Printf(" Client:    %s\n", conf.Name)
	fmt.Printf(" Listen:    %s (Ext: %s)\n", addr, extAddr)
	fmt.Printf(" WSBroker:  %s\n", conf.WSBroker)
	fmt.Printf(" Channels:  %v\n", conf.Channels)
	fmt.Printf(" WSDL URL:  %s/TagService?wsdl\n", extAddr)
	fmt.Println("==================================================")

	// 9. Graceful shutdown on OS interrupt
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	logger.Info().Msg("Shutting down almaproxy...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error().Err(err).Msg("error during server shutdown")
	}
	logger.Info().Msg("almaproxy stopped successfully")
}
