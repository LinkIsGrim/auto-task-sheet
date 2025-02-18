# Sniffer

- Should check website every ~1min.
- Multi-part.

## Execution
- Single dockerfile entrypoint

## Environment
| Variable   | Type   | Description |
| ---------- | ------ | ----------- |
| GINCANA_ID | String | Appended to `http://equipeblackout.com/?q=tarefas&g=`, can only be defined after first task is posted |

## Components
- Scraper: read website and download PDFs
- Parser: extract data from PDFs using OCR and output as JSON file for each PDF (filename: MD5checksum.json)
- Client: post data to API Server CreateTasks RPC, get data from JSON output, task UUID should be MD5checksum

## Services
None.

## Volumes
Single volume for entire deployment.

## Network
Bridge.

## RPCs
| RPC         | Inbound | Outbound |
| ----------- | ------- | -------- |
| CreateTasks | false   | true     |
