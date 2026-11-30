# Alma RFID Proxy (`almaproxy`)

`almaproxy` is a high-performance, lightweight daemon and SOAP proxy service that connects **Ex Libris Alma** library management workstations with RFID antenna pads, barcode scanners, and self-checkout hardware via the **Open-LibraryConnect** ecosystem (`wsbroker` / `go-libraryclient`).

It implements the **3M 896 Arbiter** (`MMM.Arbiter.ServiceModel`) and **Bibliotheca** WCF SOAP protocols required by Ex Libris Alma for automatic book detection, check-out / check-in AFI security toggling, and tag encoding.

---

## Key Features

- **Alma TagService Compatibility**: Fully implements standard Alma RFID endpoints (`/TagService` and `/:channel/TagService`).
- **3M Arbiter & Bibliotheca Protocol Support**: Handles `GetItems`, `GetTag`, `SetTagSecurity`, `SetSecurity`, `WriteTag`, `WriteItems`, `ConnectReader`, `IsOnline`, `Ping`, and dynamic WSDL retrieval (`?wsdl`).
- **Multi-Channel & Multi-Workstation Routing**: Supports global endpoints as well as isolated channel endpoints (e.g. `/mediathek01/TagService`).
- **WebSocket Broker Integration**: Connects to `wsbroker` to receive real-time NFC/RFID scans (`TagReadEvent`), barcode scans (`BarcodeReadEvent`), and field clearance (`TagsClearedEvent`).
- **RPC Command Dispatching**: Sends secure AFI write (`WriteAFI`) and tag encoding (`WriteTag`) commands directly to connected RFID readers over mTLS.
- **Resilient & Thread-Safe Tag Cache**: In-memory `TagStore` tracks active antenna items with fast lookup by UID, ItemID, or Barcode.
- **Enterprise Security**: Mutual TLS (mTLS) authentication via `certloader` (supporting MiniVault, local certificates, ACME, or environment tokens).

---

## Architecture Overview

```mermaid
graph TD
    subgraph "Library Workstation"
        Alma["Ex Libris Alma Client<br/>(Cloud ILS Web UI)"]
        AlmaProxy["almaproxy Daemon<br/>(SOAP Service on :5000)"]
    end

    subgraph "Broker Infrastructure"
        WSBroker["wsbroker<br/>(WebSocket Broker with mTLS)"]
    end

    subgraph "RFID & Barcode Hardware"
        RFIDReader["NFC / RFID Reader Pad<br/>(e.g. FEIG / ISO 28560)"]
        BarcodeScanner["barcode-headless<br/>(HID Barcode Scanner)"]
        MockReader["mockreader<br/>(Hardware Emulator)"]
    end

    Alma -- "SOAP 1.1 HTTP<br/>(GetItems / SetTagSecurity)" --> AlmaProxy
    AlmaProxy -- "mTLS WebSocket<br/>(wsbrokerclient)" --> WSBroker
    RFIDReader -- "TagRead / TagsCleared" --> WSBroker
    BarcodeScanner -- "BarcodeRead" --> WSBroker
    MockReader -- "TagRead / TagsCleared" --> WSBroker
    WSBroker -- "WriteAFI / WriteTag RPC" --> RFIDReader
```

---

## Protocols & Workflows

### 1. Item Polling & Detection (`GetItems` / `GetTag`)

When an operator opens a loan, return, or item details screen in Alma, Alma continuously polls the local `TagService` to discover items placed on the reader pad.

```mermaid
sequenceDiagram
    autonumber
    participant Alma as Ex Libris Alma
    participant Proxy as almaproxy (:5000)
    participant Broker as wsbroker
    participant Reader as RFID Reader Pad

    Reader->>Broker: TagReadEvent (UID, ItemID, AFI=07)
    Broker->>Proxy: Dispatch TagReadEvent
    Note over Proxy: TagStore updates active tag item

    Alma->>Proxy: POST /TagService (SOAP GetItems)
    Proxy-->>Alma: 200 OK (GetItemsResponse: ItemID, IsSecured=Yes, ISO 28560-2)
    Note over Alma: Alma displays item barcode and security status
```

### 2. Security Status Update (`SetTagSecurity`)

During loan (checkout) or return (checkin), Alma sends a `SetTagSecurity` SOAP request to change the AFI (Application Family Identifier) byte on the RFID chip (e.g., `07` for secured / in-library, `C2` for unsecured / on-loan).

```mermaid
sequenceDiagram
    autonumber
    participant Alma as Ex Libris Alma
    participant Proxy as almaproxy (:5000)
    participant Broker as wsbroker
    participant Reader as RFID Reader Pad

    Alma->>Proxy: POST /TagService (SOAP SetTagSecurity: IsSecured=false)
    Proxy->>Broker: RPC WriteAFIRequest (AFI=C2, Target=SourceReader)
    Broker->>Reader: Execute 15693 WriteAFI command
    Reader-->>Broker: WriteAFIResponse (Status=OK)
    Broker-->>Proxy: WriteAFIResponse Confirmed
    Note over Proxy: TagStore updates tag AFI to C2
    Proxy-->>Alma: 200 OK (SetTagSecurityResponse: Success=true)
    Note over Alma: Alma confirms item checked out & unsecured
```

### 3. Tag Encoding (`WriteTag` / `WriteItems`)

When encoding blank tags with item metadata (barcode/ItemID, ISIL library identifier, usage type, and security):

```mermaid
sequenceDiagram
    autonumber
    participant Alma as Ex Libris Alma
    participant Proxy as almaproxy (:5000)
    participant Broker as wsbroker
    participant Reader as RFID Reader Pad

    Alma->>Proxy: POST /TagService (SOAP WriteTag: ItemID="BC-12345", Security="Protected")
    Proxy->>Broker: RPC WriteTagRequest (ItemID="BC-12345", ISIL="CH-001596-0", AFI="07")
    Broker->>Reader: Encode ISO 28560-2 Data Blocks & Set AFI
    Reader-->>Broker: WriteTagResponse (Status=OK)
    Broker-->>Proxy: WriteTagResponse Confirmed
    Note over Proxy: TagStore updates ItemID and AFI
    Proxy-->>Alma: 200 OK (WriteTagResponse: Success=true)
    Note over Alma: Tag successfully encoded
```

---

## Configuration Reference

`almaproxy` can be configured using a TOML configuration file or default fallback.

```toml
# Listen address for local Alma TagService HTTP endpoints
addr = "localhost:5000"
extaddr = "http://localhost:5000"

# Unique client identifier for WSBroker authentication
name = "mediathek:almaproxy:01"

# WebSocket broker endpoint
wsbroker = "https://localhost:8765"

# Channels to subscribe to on the broker
channels = ["mediathek01"]

# Default reader station identifier
default_reader = "rfid-reader-station-01"

# Default library ISIL code (formatted as Country-ISIL)
default_isil = "CH-001596-0"

# Default AFI (07 = Secured, C2 = Unsecured)
default_afi = "07"

# Maximum scanned tags retained in memory cache
max_tags = 100

# Client mTLS certificate configuration (MiniVault or file pair)
[clienttls.vault]
addr = "https://localhost:8200"
tokentype = "file"
token = "certs/token.txt"
capath = "certs/minivault.ca.pem"
certtype = "pair"
cert = "certs/slsp/almaproxy.cert.pem"
key = "certs/slsp/almaproxy.key.pem"
```

---

## Endpoints

| Method | Path | Description |
|---|---|---|
| `GET` | `/TagService?wsdl` | Returns Alma TagService WSDL XML definition |
| `GET` | `/TagService` | Health and status message (`Alma RFID TagService (SOAP) aktiv`) |
| `POST` | `/TagService` | Main SOAP 1.1 dispatcher (GetItems, GetTag, SetTagSecurity, WriteTag, etc.) |
| `OPTIONS` | `/TagService` | CORS preflight handler (returns `200 OK` with allowed headers) |
| `GET` | `/:channel/TagService?wsdl` | Channel-isolated WSDL definition |
| `POST` | `/:channel/TagService` | Channel-isolated SOAP 1.1 dispatcher |

---

## Installation & Usage

### Build from Source

```bash
# Build the binary
go build -o almaproxy.exe ./cmd/almaproxy

# Run with custom configuration
./almaproxy.exe -config config/almaproxy.toml
```

### Running Tests

```bash
go test -v ./...
```

---

## Package Structure

- `cmd/almaproxy`: Application entrypoint, configuration loader, and daemon lifecycle.
- `pkg/alma`: Pure SOAP 1.1 / WCF Arbiter data models, request parsers, response envelopes, AFI converters, and WSDL.
- `pkg/server`: Gin-based HTTP server, routing, SOAP handlers, and thread-safe `TagStore`.
- `config`: Default embedded TOML configuration.
- `docs`: Technical documentation, protocol specifications, and diagrams.

---

## License

Apache License 2.0. See [LICENSE](LICENSE) for details.
