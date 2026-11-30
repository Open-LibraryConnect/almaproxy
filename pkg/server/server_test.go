package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Open-LibraryConnect/go-libraryclient/pkg/libraryclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockRFIDClient struct {
	libraryclient.Client
	lastWriteAFIReq *libraryclient.WriteAFIRequest
	lastWriteTagReq *libraryclient.WriteTagRequest
}

func (m *mockRFIDClient) WriteAFI(ctx context.Context, target string, req libraryclient.WriteAFIRequest) (*libraryclient.WriteAFIResponse, error) {
	m.lastWriteAFIReq = &req
	return &libraryclient.WriteAFIResponse{
		Data: libraryclient.WriteAFIResponseData{
			Status:         "ok",
			UID:            req.UID,
			SuccessfulUIDs: req.UIDs,
			AFI:            req.AFI,
		},
	}, nil
}

func (m *mockRFIDClient) BroadcastAFI(ctx context.Context, channel string, req libraryclient.WriteAFIRequest) error {
	m.lastWriteAFIReq = &req
	return nil
}

func (m *mockRFIDClient) WriteTag(ctx context.Context, target string, req libraryclient.WriteTagRequest) (*libraryclient.WriteTagResponse, error) {
	m.lastWriteTagReq = &req
	return &libraryclient.WriteTagResponse{
		Data: libraryclient.WriteTagResponseData{
			Status: "ok",
			UID:    req.UID,
			ItemID: req.ItemID,
			AFI:    req.AFI,
		},
	}, nil
}

func setupTestServer(t *testing.T) (*Server, *TagStore, *mockRFIDClient) {
	store := NewTagStore(50)
	mockClient := &mockRFIDClient{}

	srv, err := NewServer(Config{
		Addr:        "localhost:5000",
		ExtAddr:     "http://localhost:5000",
		ClientName:  "test-almaproxy",
		Channels:    []string{"all", "mediathek01"},
		DefaultISIL: "CH-001596-0",
		DefaultAFI:  "07",
		TagStore:    store,
		RFIDClient:  mockClient,
	})
	require.NoError(t, err)

	return srv, store, mockClient
}

func TestSOAP_WSDLAndStatus(t *testing.T) {
	srv, _, _ := setupTestServer(t)

	// 1. GET /TagService?wsdl
	reqWSDL := httptest.NewRequest(http.MethodGet, "/TagService?wsdl", nil)
	recWSDL := httptest.NewRecorder()
	srv.Router().ServeHTTP(recWSDL, reqWSDL)

	assert.Equal(t, http.StatusOK, recWSDL.Code)
	bodyWSDL := recWSDL.Body.String()
	assert.Contains(t, bodyWSDL, "wsdl:definitions")
	assert.Contains(t, bodyWSDL, "GetItems")
	assert.Contains(t, bodyWSDL, "SetTagSecurity")

	// 2. GET /TagService status
	reqStatus := httptest.NewRequest(http.MethodGet, "/TagService", nil)
	recStatus := httptest.NewRecorder()
	srv.Router().ServeHTTP(recStatus, reqStatus)

	assert.Equal(t, http.StatusOK, recStatus.Code)
	assert.Contains(t, recStatus.Body.String(), "Alma RFID TagService (SOAP) aktiv")

	// 3. GET /:channel/TagService?wsdl
	reqChanWSDL := httptest.NewRequest(http.MethodGet, "/mediathek01/TagService?wsdl", nil)
	recChanWSDL := httptest.NewRecorder()
	srv.Router().ServeHTTP(recChanWSDL, reqChanWSDL)

	assert.Equal(t, http.StatusOK, recChanWSDL.Code)
	assert.Contains(t, recChanWSDL.Body.String(), "wsdl:definitions")
}

func TestSOAP_PingAndIsOnline(t *testing.T) {
	srv, _, _ := setupTestServer(t)

	// Ping
	pingXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><Ping xmlns="http://tempuri.org/" /></s:Body></s:Envelope>`
	reqPing := httptest.NewRequest(http.MethodPost, "/TagService", bytes.NewBufferString(pingXML))
	reqPing.Header.Set("SOAPAction", `"http://tempuri.org/Ping"`)
	recPing := httptest.NewRecorder()
	srv.Router().ServeHTTP(recPing, reqPing)

	assert.Equal(t, http.StatusOK, recPing.Code)
	assert.Contains(t, recPing.Body.String(), "<PingResult>OK</PingResult>")

	// IsOnline
	onlineXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><IsOnline xmlns="http://tempuri.org/" /></s:Body></s:Envelope>`
	reqOnline := httptest.NewRequest(http.MethodPost, "/TagService", bytes.NewBufferString(onlineXML))
	reqOnline.Header.Set("SOAPAction", `"http://tempuri.org/IsOnline"`)
	recOnline := httptest.NewRecorder()
	srv.Router().ServeHTTP(recOnline, reqOnline)

	assert.Equal(t, http.StatusOK, recOnline.Code)
	assert.Contains(t, recOnline.Body.String(), "<IsOnlineResult>true</IsOnlineResult>")

	// ConnectReader
	connXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><ConnectReader xmlns="http://tempuri.org/" /></s:Body></s:Envelope>`
	reqConn := httptest.NewRequest(http.MethodPost, "/TagService", bytes.NewBufferString(connXML))
	reqConn.Header.Set("SOAPAction", `"http://tempuri.org/ConnectReader"`)
	recConn := httptest.NewRecorder()
	srv.Router().ServeHTTP(recConn, reqConn)

	assert.Equal(t, http.StatusOK, recConn.Code)
	assert.Contains(t, recConn.Body.String(), "<ConnectReaderResult>true</ConnectReaderResult>")
}

func TestSOAP_GetItems_EmptyAndPopulated(t *testing.T) {
	srv, store, _ := setupTestServer(t)

	// 1. Empty state
	getItemsXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><GetItems xmlns="http://tempuri.org/" /></s:Body></s:Envelope>`
	req := httptest.NewRequest(http.MethodPost, "/TagService", bytes.NewBufferString(getItemsXML))
	req.Header.Set("SOAPAction", `"http://tempuri.org/GetItems"`)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "GetItemsResponse")
	assert.False(t, strings.Contains(rec.Body.String(), "<a:Item>"))

	// 2. Add tag to store
	store.AddOrUpdateTag(&TagItem{
		UID:      "E004015099887766",
		ItemID:   "BC-3M-12345",
		AFI:      "07", // Secured
		Channel:  "mediathek01",
		Source:   "reader-01",
		ReaderID: "reader-01",
	})

	req2 := httptest.NewRequest(http.MethodPost, "/mediathek01/TagService", bytes.NewBufferString(getItemsXML))
	req2.Header.Set("SOAPAction", `"http://tempuri.org/GetItems"`)
	rec2 := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec2, req2)

	assert.Equal(t, http.StatusOK, rec2.Code)
	body := rec2.Body.String()
	assert.Contains(t, body, "<a:Id>BC-3M-12345</a:Id>")
	assert.Contains(t, body, "<a:IsSecured>Yes</a:IsSecured>")
	assert.Contains(t, body, "<a:Id>E004015099887766</a:Id>")
}

func TestSOAP_GetTag_EmptyAndPopulated(t *testing.T) {
	srv, store, _ := setupTestServer(t)

	getTagXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><GetTag xmlns="http://tempuri.org/" /></s:Body></s:Envelope>`

	// 1. Empty state
	req := httptest.NewRequest(http.MethodPost, "/TagService", bytes.NewBufferString(getTagXML))
	req.Header.Set("SOAPAction", `"http://tempuri.org/GetTag"`)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<Success>false</Success>")
	assert.Contains(t, rec.Body.String(), "<SecurityStatus>Undefined</SecurityStatus>")

	// 2. Add tag
	store.AddOrUpdateTag(&TagItem{
		UID:     "E004015011223344",
		ItemID:  "BOOK-99999",
		AFI:     "C2", // Unsecured
		Channel: "mediathek01",
		Source:  "reader-01",
	})

	req2 := httptest.NewRequest(http.MethodPost, "/mediathek01/TagService", bytes.NewBufferString(getTagXML))
	req2.Header.Set("SOAPAction", `"http://tempuri.org/GetTag"`)
	rec2 := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec2, req2)

	assert.Equal(t, http.StatusOK, rec2.Code)
	body := rec2.Body.String()
	assert.Contains(t, body, "<Success>true</Success>")
	assert.Contains(t, body, "<ItemIdentifier>BOOK-99999</ItemIdentifier>")
	assert.Contains(t, body, "<SecurityStatus>Unprotected</SecurityStatus>")
}

func TestSOAP_SetTagSecurity(t *testing.T) {
	srv, store, mockClient := setupTestServer(t)

	store.AddOrUpdateTag(&TagItem{
		UID:     "E0040150AABBCCDD",
		ItemID:  "ITEM-SEC-01",
		AFI:     "07", // Initially secured
		Channel: "mediathek01",
		Source:  "reader-pad-01",
	})

	// SetTagSecurity to Unsecured (false)
	setSecXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><SetTagSecurity xmlns="http://tempuri.org/"><TagID>E0040150AABBCCDD</TagID><IsSecured>false</IsSecured></SetTagSecurity></s:Body></s:Envelope>`
	req := httptest.NewRequest(http.MethodPost, "/mediathek01/TagService", bytes.NewBufferString(setSecXML))
	req.Header.Set("SOAPAction", `"http://tempuri.org/SetTagSecurity"`)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<SetTagSecurityResult>true</SetTagSecurityResult>")
	require.NotNil(t, mockClient.lastWriteAFIReq)
	assert.Equal(t, libraryclient.AFIUnsecured, mockClient.lastWriteAFIReq.AFI)

	// Verify local store was updated
	tag := store.FindTag("E0040150AABBCCDD", "", "mediathek01")
	require.NotNil(t, tag)
	assert.Equal(t, libraryclient.AFIUnsecured, tag.AFI)
}

func TestSOAP_WriteTag(t *testing.T) {
	srv, store, mockClient := setupTestServer(t)

	store.AddOrUpdateTag(&TagItem{
		UID:     "E0040150WRITE001",
		ItemID:  "OLD-ITEM-01",
		AFI:     "C2",
		Channel: "mediathek01",
		Source:  "reader-pad-01",
	})

	writeTagXML := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><WriteTag xmlns="http://tempuri.org/"><ItemIdentifier>NEW-ITEM-888</ItemIdentifier><SecurityStatus>Protected</SecurityStatus></WriteTag></s:Body></s:Envelope>`
	req := httptest.NewRequest(http.MethodPost, "/mediathek01/TagService", bytes.NewBufferString(writeTagXML))
	req.Header.Set("SOAPAction", `"http://tempuri.org/WriteTag"`)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<WriteTagResult>true</WriteTagResult>")
	require.NotNil(t, mockClient.lastWriteTagReq)
	assert.Equal(t, "NEW-ITEM-888", mockClient.lastWriteTagReq.ItemID)
	assert.Equal(t, libraryclient.AFISecured, mockClient.lastWriteTagReq.AFI)

	// Verify store updated
	tag := store.FindTag("E0040150WRITE001", "", "mediathek01")
	require.NotNil(t, tag)
	assert.Equal(t, "NEW-ITEM-888", tag.ItemID)
	assert.Equal(t, libraryclient.AFISecured, tag.AFI)
}
