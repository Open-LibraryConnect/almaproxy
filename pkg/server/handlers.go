package server

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Open-LibraryConnect/almaproxy/pkg/alma"
	"github.com/Open-LibraryConnect/go-libraryclient/pkg/libraryclient"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleSOAPTagService(c *gin.Context) {
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.String(http.StatusBadRequest, "Invalid request body")
		return
	}

	soapAction := c.GetHeader("SOAPAction")
	soapAction = strings.Trim(soapAction, "\"")

	var env alma.Envelope
	if err := xml.Unmarshal(bodyBytes, &env); err != nil {
		if s.logger != nil {
			s.logger.Warn().Err(err).Msg("Fehler beim Parsen des SOAP Envelopes")
		}
	}

	innerXML := string(env.Body.Content)
	if innerXML == "" {
		innerXML = string(bodyBytes)
	}

	if s.logger != nil {
		s.logger.Debug().
			Str("soapAction", soapAction).
			Str("channel", c.Param("channel")).
			Str("body", string(bodyBytes)).
			Msg("Alma SOAP TagService Anfrage empfangen")
	}

	innerBytes := []byte(innerXML)
	switch {
	case strings.Contains(soapAction, "GetItems") || alma.IsGetItems(innerBytes):
		s.handleSOAPGetItems(c)
	case strings.Contains(soapAction, "GetTag") || alma.IsGetTag(innerBytes):
		s.handleSOAPGetTag(c)
	case strings.Contains(soapAction, "SetTagSecurity") || strings.Contains(soapAction, "SetSecurity") || alma.IsSetTagSecurity(innerBytes):
		s.handleSOAPSetTagSecurity(c, innerBytes)
	case strings.Contains(soapAction, "WriteItems") || alma.IsWriteItems(innerBytes):
		s.handleSOAPWriteItems(c, innerBytes)
	case strings.Contains(soapAction, "WriteTag") || alma.IsWriteTag(innerBytes):
		s.handleSOAPWriteTag(c, innerBytes)
	case strings.Contains(soapAction, "ConnectReader") || alma.IsConnectReader(innerBytes):
		s.handleSOAPConnectReader(c)
	case strings.Contains(soapAction, "IsOnline") || alma.IsIsOnline(innerBytes):
		s.handleSOAPIsOnline(c)
	case strings.Contains(soapAction, "Ping") || alma.IsPing(innerBytes):
		s.handleSOAPPing(c)
	default:
		s.handleSOAPGetItems(c)
	}
}

func (s *Server) handleSOAPWSDL(c *gin.Context) {
	_, hasWSDL := c.GetQuery("wsdl")
	if !hasWSDL {
		_, hasWSDL = c.GetQuery("WSDL")
	}

	if hasWSDL {
		c.Header("Content-Type", "text/xml; charset=utf-8")
		c.String(http.StatusOK, alma.TagServiceWSDL)
		return
	}

	c.String(http.StatusOK, "Alma RFID TagService (SOAP) aktiv")
}

func (s *Server) handleSOAPConnectReader(c *gin.Context) {
	resp := alma.ConnectReaderResponse{
		ConnectReaderResult: true,
	}
	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPIsOnline(c *gin.Context) {
	resp := alma.IsOnlineResponse{
		IsOnlineResult: "true",
	}
	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPPing(c *gin.Context) {
	resp := alma.PingResponse{
		PingResult: "OK",
	}
	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPGetItems(c *gin.Context) {
	channel := c.Param("channel")
	if channel == "" {
		channel = c.Query("channel")
	}

	activeTags := s.store.GetActiveTags(channel)

	var items []alma.ArbiterItem
	for _, tag := range activeTags {
		itemIdentifier := tag.ItemID
		if itemIdentifier == "" {
			itemIdentifier = tag.UID
		}
		isSecuredStr := "No"
		isTagSecuredStr := "false"
		if alma.SecurityStatusToAFI(alma.AFIToSecurityStatus(tag.AFI)) == libraryclient.AFISecured {
			isSecuredStr = "Yes"
			isTagSecuredStr = "true"
		}

		setNumber := "1"
		if tag.PartNo > 0 {
			setNumber = fmt.Sprintf("%d", tag.PartNo)
		}
		setSize := "1"
		if tag.Parts > 0 {
			setSize = fmt.Sprintf("%d", tag.Parts)
		}
		mediaType := "0"
		if tag.UsageType > 0 {
			mediaType = fmt.Sprintf("%d", tag.UsageType)
		}

		fields := []alma.ArbiterTagField{
			{Name: "ItemID", Type: "String", Value: itemIdentifier},
			{Name: "SetNumber", Type: "UnsignedInteger32", Value: setNumber},
			{Name: "SetSize", Type: "UnsignedInteger32", Value: setSize},
			{Name: "MediaType", Type: "UnsignedInteger32", Value: mediaType},
			{Name: "BranchID", Type: "UnsignedInteger32", Value: "1"},
			{Name: "LibraryID", Type: "UnsignedInteger32", Value: "1"},
			{Name: "MagMedia", Type: "UnsignedInteger32", Value: "0"},
			{Name: "CustomData", Type: "UnsignedInteger32", Value: "0"},
		}

		arbiterTag := alma.ArbiterTag{
			ID:           tag.UID,
			IsTagSecured: isTagSecuredStr,
			TagFormat:    "ISO 28560-2",
			Type:         "Item",
		}

		items = append(items, alma.ArbiterItem{
			Fields:        fields,
			ID:            itemIdentifier,
			IsSecured:     isSecuredStr,
			IsValid:       "True",
			TagFormatName: "ISO 28560-2",
			Type:          "Item",
			Tag:           arbiterTag,
		})
	}

	resp := alma.GetItemsResponse{
		GetItemsResult: alma.GetItemsResult{
			XmlnsA: alma.NamespaceArbiter,
			XmlnsI: alma.NamespaceXMLSchemaInst,
			Items:  items,
		},
	}

	if s.logger != nil {
		s.logger.Info().
			Int("count", len(items)).
			Interface("items", items).
			Msg("Alma SOAP GetItems: 3M Arbiter Tags erfolgreich abgefragt")
	}

	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPGetTag(c *gin.Context) {
	channel := c.Param("channel")
	if channel == "" {
		channel = c.Query("channel")
	}

	activeTags := s.store.GetActiveTags(channel)

	if len(activeTags) > 0 {
		firstTag := activeTags[0]
		itemIdentifier := firstTag.ItemID
		if itemIdentifier == "" {
			itemIdentifier = firstTag.UID
		}

		secStatus := alma.AFIToSecurityStatus(firstTag.AFI)

		resp := alma.GetTagResponse{
			Success:        true,
			ItemIdentifier: itemIdentifier,
			SecurityStatus: secStatus,
		}

		if s.logger != nil {
			s.logger.Info().
				Str("itemIdentifier", itemIdentifier).
				Str("uid", firstTag.UID).
				Str("afi", firstTag.AFI).
				Str("securityStatus", secStatus).
				Msg("Alma SOAP GetTag: Tag erfolgreich abgefragt")
		}

		sendSOAPResponse(c, resp)
		return
	}

	// No active tags on antenna pad
	resp := alma.GetTagResponse{
		Success:        false,
		ItemIdentifier: "",
		SecurityStatus: alma.SecurityStatusUndefined,
	}

	if s.logger != nil {
		s.logger.Info().Msg("Alma SOAP GetTag: Keine aktiven Tags auf dem Reader")
	}

	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPSetTagSecurity(c *gin.Context, rawBody []byte) {
	req := alma.ParseSetTagSecurityRequest(rawBody)
	channel := c.Param("channel")
	if channel == "" {
		channel = c.Query("channel")
	}

	targetAFI := libraryclient.AFIUnsecured
	if req.IsSecured {
		targetAFI = libraryclient.AFISecured
	}

	if s.logger != nil {
		s.logger.Info().
			Str("tagId", req.TagID).
			Str("barcode", req.Barcode).
			Bool("isSecured", req.IsSecured).
			Str("targetAFI", targetAFI).
			Msg("Alma SOAP SetTagSecurity empfangen")
	}

	targetTag := s.store.FindTag(req.TagID, req.Barcode, channel)

	ctx := c.Request.Context()
	targetReader := channel
	var targetSource string
	var targetReaderID string
	if targetTag != nil {
		targetSource = targetTag.Source
		targetReaderID = targetTag.ReaderID
	}
	if targetSource == "" {
		targetSource = targetReaderID
	}
	if targetSource == "" {
		targetSource = targetReader
	}

	success := true
	if s.rfidClient != nil {
		afiReq := libraryclient.WriteAFIRequest{
			AFI: targetAFI,
		}
		if targetTag != nil && targetTag.UID != "" {
			afiReq.UID = targetTag.UID
			afiReq.UIDs = []string{targetTag.UID}
		}

		var writeErr error
		if targetSource != "" {
			_, writeErr = s.rfidClient.WriteAFI(ctx, targetSource, afiReq)
		} else if targetReader != "" {
			writeErr = s.rfidClient.BroadcastAFI(ctx, targetReader, afiReq)
		} else {
			writeErr = s.rfidClient.BroadcastAFI(ctx, "all", afiReq)
		}

		if writeErr != nil {
			if s.logger != nil {
				s.logger.Error().Err(writeErr).Msg("Fehler beim Senden des SetTagSecurity AFI Befehls an RFID Client")
			}
			success = false
		} else {
			if s.logger != nil {
				s.logger.Info().
					Str("targetAFI", targetAFI).
					Str("targetSource", targetSource).
					Msg("SetTagSecurity AFI erfolgreich via RPC geschrieben")
			}
		}
	} else {
		if s.logger != nil {
			s.logger.Warn().Msg("Kein RFID Client konfiguriert - SetTagSecurity wird nur lokal simuliert")
		}
	}

	if targetTag != nil && success {
		s.store.SetTagAFI(targetTag.UID, targetAFI)
	}

	soapAction := c.GetHeader("SOAPAction")
	if strings.Contains(soapAction, "Bibliotheca") || strings.Contains(string(rawBody), "SetSecurity") {
		resp := alma.SetSecurityResponse{
			SetSecurityResult: success,
		}
		sendSOAPResponse(c, resp)
		return
	}

	resp := alma.SetTagSecurityResponse{
		SetTagSecurityResult: success,
	}
	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPWriteTag(c *gin.Context, rawBody []byte) {
	req := alma.ParseWriteTagRequest(rawBody)
	channel := c.Param("channel")
	if channel == "" {
		channel = c.Query("channel")
	}

	if s.logger != nil {
		s.logger.Info().
			Str("tagUID", req.TagUID).
			Str("itemId", req.ItemIdentifier).
			Str("isSecured", req.IsSecured).
			Msg("Alma SOAP WriteTag empfangen")
	}

	targetTag := s.store.FindTag(req.TagUID, req.ItemIdentifier, channel)

	ctx := c.Request.Context()
	targetReader := channel
	var targetSource string
	if targetTag != nil {
		targetSource = targetTag.Source
		if targetSource == "" {
			targetSource = targetTag.ReaderID
		}
	}
	if targetSource == "" {
		targetSource = targetReader
	}

	targetAFI := alma.SecurityStatusToAFI(req.IsSecured)
	if targetAFI == "" {
		targetAFI = s.cfg.DefaultAFI
	}
	if targetAFI == "" {
		targetAFI = libraryclient.AFISecured
	}

	success := true
	if s.rfidClient != nil && (req.ItemIdentifier != "" || req.TagUID != "") {
		tagUID := req.TagUID
		if tagUID == "" && targetTag != nil {
			tagUID = targetTag.UID
		}

		writeReq := libraryclient.WriteTagRequest{
			UID:    tagUID,
			ItemID: req.ItemIdentifier,
			ISIL:   s.cfg.DefaultISIL,
			AFI:    targetAFI,
		}

		if targetSource != "" {
			_, err := s.rfidClient.WriteTag(ctx, targetSource, writeReq)
			if err != nil {
				if s.logger != nil {
					s.logger.Error().Err(err).Msg("Fehler beim Senden des WriteTag Befehls an RFID Client")
				}
				success = false
			}
		}
	}

	if targetTag != nil && success {
		if req.ItemIdentifier != "" {
			targetTag.ItemID = req.ItemIdentifier
		}
		if targetAFI != "" {
			s.store.SetTagAFI(targetTag.UID, targetAFI)
		}
	}

	resp := alma.WriteTagResponse{
		WriteTagResult: success,
	}
	sendSOAPResponse(c, resp)
}

func (s *Server) handleSOAPWriteItems(c *gin.Context, rawBody []byte) {
	req := alma.ParseWriteTagRequest(rawBody)
	channel := c.Param("channel")
	if channel == "" {
		channel = c.Query("channel")
	}

	if s.logger != nil {
		s.logger.Info().
			Str("itemId", req.ItemIdentifier).
			Str("isSecured", req.IsSecured).
			Msg("Alma SOAP WriteItems empfangen")
	}

	targetTag := s.store.FindTag(req.TagUID, req.ItemIdentifier, channel)

	ctx := c.Request.Context()
	targetReader := channel
	var targetSource string
	if targetTag != nil {
		targetSource = targetTag.Source
		if targetSource == "" {
			targetSource = targetTag.ReaderID
		}
	}
	if targetSource == "" {
		targetSource = targetReader
	}

	targetAFI := alma.SecurityStatusToAFI(req.IsSecured)
	if targetAFI == "" {
		targetAFI = s.cfg.DefaultAFI
	}
	if targetAFI == "" {
		targetAFI = libraryclient.AFISecured
	}

	success := true
	if s.rfidClient != nil && req.ItemIdentifier != "" {
		tagUID := req.TagUID
		if tagUID == "" && targetTag != nil {
			tagUID = targetTag.UID
		}

		writeReq := libraryclient.WriteTagRequest{
			UID:    tagUID,
			ItemID: req.ItemIdentifier,
			ISIL:   s.cfg.DefaultISIL,
			AFI:    targetAFI,
		}

		if targetSource != "" {
			_, err := s.rfidClient.WriteTag(ctx, targetSource, writeReq)
			if err != nil {
				if s.logger != nil {
					s.logger.Error().Err(err).Msg("Fehler beim Senden des WriteItems Befehls an RFID Client")
				}
				success = false
			}
		}
	}

	if targetTag != nil && success {
		if req.ItemIdentifier != "" {
			targetTag.ItemID = req.ItemIdentifier
		}
		if targetAFI != "" {
			s.store.SetTagAFI(targetTag.UID, targetAFI)
		}
	}

	resp := alma.WriteItemsResponse{
		WriteItemsResult: success,
	}
	sendSOAPResponse(c, resp)
}

func sendSOAPResponse(c *gin.Context, payload any) {
	c.Header("Content-Type", "text/xml; charset=utf-8")
	env := alma.NewSOAPEnvelopeResponse(payload)
	xmlData, err := xml.MarshalIndent(env, "", "  ")
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to marshal SOAP response")
		return
	}
	c.String(http.StatusOK, xml.Header+string(xmlData))
}
