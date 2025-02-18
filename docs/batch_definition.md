# Batch Object Definition

| Param  | Type      | Info                                                          |
| ------ | --------- | ------------------------------------------------------------- |
| Number | Integer   | Batch number                                                  |
| Tasks  | []string  | Array of UUIDs for tasks in the batch                         |
| Deliv. | Timestamp | Batch delivery time                                           |
| Window | Integer   | Minutes from Deliv. until we can no longer deliver the batch. |

Ideally, it should be possible to generate a report table (CSV? XLSX? Google Sheets?) for the batch, listing completed tasks with their relevant info: number, name & deliverables. This table should be sorted by task number.
