# Alma RFID Integration Protocol Specification (`almaproxy`)

## Introduction

Ex Libris Alma interacts with local RFID workstations through SOAP 1.1 Web Services over HTTP. Historically, vendors implemented either the **3M 896 Arbiter** (`MMM.Arbiter.ServiceModel`) or **Bibliotheca** RFID Pad protocol.

`almaproxy` acts as a unified proxy implementing both interfaces, mapping incoming XML calls to asynchronous events and RPC commands over **Open-LibraryConnect** `wsbroker`.

---

## Detailed Data Flow Architecture

```mermaid
flowchart TB
    subgraph AlmaWorkstation["Alma Library Workstation"]
        AlmaBrowser["Alma Cloud Browser Session"]
        LocalProxy["almaproxy (:5000)"]
        TagStore[("In-Memory TagStore<br/>- Active Tags<br/>- Barcode Index<br/>- AFI Cache")]
    end

    subgraph BrokerInfrastructure["WSBroker Ecosystem"]
        WSB["wsbroker (WSS :8765)"]
    end

    subgraph HardwareReaders["Hardware & Emulators"]
        DeskPad["RFID Antenna Pad"]
        Scanner["Barcode Scanner (HID)"]
    end

    AlmaBrowser -->|"SOAP 1.1 HTTP<br/>(GetItems / SetTagSecurity)"| LocalProxy
    LocalProxy <-->|"Fast Read / Write"| TagStore
    LocalProxy <-->|"mTLS WebSockets"| WSB
    DeskPad -->|"TagReadEvent"| WSB
    Scanner -->|"BarcodeReadEvent"| WSB
    WSB -->|"WriteAFI / WriteTag RPC"| DeskPad
```

---

## SOAP 1.1 Protocol Specifications

### 1. `GetItems` (3M Arbiter Protocol)

`GetItems` returns all active items detected on the reader pad.

#### Request Envelope
```xml
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">
  <s:Body>
    <GetItems xmlns="http://tempuri.org/" />
  </s:Body>
</s:Envelope>
```

#### Response Envelope
```xml
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Header/>
  <soapenv:Body>
    <GetItemsResponse xmlns="http://tempuri.org/">
      <GetItemsResult xmlns:a="http://schemas.datacontract.org/2004/07/MMM.Arbiter.ServiceModel" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">
        <a:Item>
          <a:Fields>
            <a:TagField><a:Name>ItemID</a:Name><a:Type>String</a:Type><a:Value>BC-3M-12345</a:Value></a:TagField>
            <a:TagField><a:Name>SetNumber</a:Name><a:Type>UnsignedInteger32</a:Type><a:Value>1</a:Value></a:TagField>
            <a:TagField><a:Name>SetSize</a:Name><a:Type>UnsignedInteger32</a:Type><a:Value>1</a:Value></a:TagField>
            <a:TagField><a:Name>MediaType</a:Name><a:Type>UnsignedInteger32</a:Type><a:Value>0</a:Value></a:TagField>
            <a:TagField><a:Name>BranchID</a:Name><a:Type>UnsignedInteger32</a:Type><a:Value>1</a:Value></a:TagField>
            <a:TagField><a:Name>LibraryID</a:Name><a:Type>UnsignedInteger32</a:Type><a:Value>1</a:Value></a:TagField>
          </a:Fields>
          <a:Id>BC-3M-12345</a:Id>
          <a:IsSecured>Yes</a:IsSecured>
          <a:IsValid>True</a:IsValid>
          <a:TagFormatName>ISO 28560-2</a:TagFormatName>
          <Type>Item</Type>
          <a:Tag>
            <a:Id>E004015099887766</a:Id>
            <a:IsTagSecured>true</a:IsTagSecured>
            <a:TagFormat>ISO 28560-2</a:TagFormat>
            <a:Type>Item</a:Type>
          </a:Tag>
        </a:Item>
      </GetItemsResult>
    </GetItemsResponse>
  </soapenv:Body>
</soapenv:Envelope>
```

---

### 2. `SetTagSecurity` (3M Arbiter / Bibliotheca Protocol)

#### Request Envelope
```xml
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">
  <s:Body>
    <SetTagSecurity xmlns="http://tempuri.org/">
      <TagID>E004015099887766</TagID>
      <IsSecured>false</IsSecured>
    </SetTagSecurity>
  </s:Body>
</s:Envelope>
```

#### Response Envelope
```xml
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Header/>
  <soapenv:Body>
    <SetTagSecurityResponse xmlns="http://tempuri.org/">
      <SetTagSecurityResult>true</SetTagSecurityResult>
    </SetTagSecurityResponse>
  </soapenv:Body>
</soapenv:Envelope>
```

---

## AFI to Alma Security Mapping

| AFI Byte (Hex) | ISO 28560 State | Alma 3M Arbiter (`IsSecured`) | Alma Generic (`SecurityStatus`) |
|---|---|---|---|
| `07` | Secured / In-Library | `Yes` / `true` | `Protected` |
| `C2` | Unsecured / On-Loan | `No` / `false` | `Unprotected` |
| Other / None | Undefined | `No` / `false` | `Undefined` |

---

## Channel Isolation & Routing

`almaproxy` supports both multi-tenant workstations and dedicated desks by exposing endpoints per channel:

- **Global Endpoint**: `http://localhost:5000/TagService` (listens to all channels).
- **Channel Endpoint**: `http://localhost:5000/:channel/TagService` (e.g. `http://localhost:5000/mediathek01/TagService`, filters tags exclusively for channel `mediathek01`).

```mermaid
graph LR
    Alma1["Alma Client A<br/>(Desk 1)"] -->|"/desk01/TagService"| Router{"almaproxy<br/>Channel Router"}
    Alma2["Alma Client B<br/>(Desk 2)"] -->|"/desk02/TagService"| Router
    Router --> TagStore1[("Desk 01 Tags")]
    Router --> TagStore2[("Desk 02 Tags")]
```
