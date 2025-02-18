# Batch Object Definition

| Param  | Type      | Info                        |
| ------ | --------- | --------------------------- |
| Number | Integer   | Batch number                |
| Tasks  | []string  | Array of tasks in the batch |
| Deliv. | Timestamp | Batch delivery time         |

Ideally, it should be possible to generate a report table (CSV? XLSX? Google Sheets?) for the batch, listing completed tasks with their relevant info: number, name & deliverables. This table should be sorted by task number.
