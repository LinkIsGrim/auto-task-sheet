# Task Object Definition

| Param        | Type                  | Info                                                              |
| ------------ | --------------------- | ----------------------------------------------------------------- |
| UUID         | String                | Unique ID for each task                                           |
| Task Number  | Integer               | Does not need to be unique                                        |
| Batch        | Integer               | What batch task needs to be delivered with, 0 for non-batch tasks |
| Scoring      | String                | Max score or scoring instructions if max scoring can't be parsed  |
| Sector       | String                | What sector is responsible for this task                          |
| Status       | String                | Current status for the task (in progress, just posted, etc).      |
| Printed      | Integer               | How many times task has been printed                              |
| File         | Bytes                 | Raw PDF, should be downloadable                                   |
| Info         | String                | Additional info, usually used for notes or delivery               |
| Team scoring | Map<Integer, Integer> | Map of scoring per-team for this task                             |
| Time created | Timestamp             | Time task was first posted, can be edited                         |
| Deliv. Start | Timestamp             | Min. Time for delivery, can match batch time                      |
| Deliv. End   | Timestamp             | Max. Time for delivery, can match batch time                      |
