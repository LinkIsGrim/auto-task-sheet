# API Server

- gRPC server.
- Handles database interaction & NTP.
- Ideally does not transform data at all.
- Single binary.

## Execution
- docker-compose with database

## Environment
| Variable    | Type    | Description |
| ----------- | ------- | ----------- |
| DB_HOSTNAME | String  | Database hostname |
| DB_PORT     | Integer | Database port     |
| GRPC_PORT   | Integer | Listen port       |

## Volumes
Single volume for database.

## Services
| Service name  | Type | Description |
| ------------- | ---- | ----------- |
| Task Service  | gRPC | Handles Task CRUD requests  |
| Batch Service | gRPC | Handles Batch CRUD requests |
| Time Service  | gRPC | Handles time-sync requests  |

### Task Service
| RPC | Input | Output | Description |
| --- | ----- | ------ | ----------- |
| CreateTask | [CreateTaskRequest]() | [CreateTaskResponse]() | Creates a task. Returns error on UUID conflicts.   |
| GetTask    | [GetTaskRequest]()    | [GetTaskResponse]()    | Gets a task. Returns error if UUID does not exist. |
| ListTasks  | [ListTasksRequest]()  | [ListTasksResponse]()  | Lists tasks according to filter.                   |
| DeleteTask | [DeleteTaskRequest]() | [DeleteTaskRequest]()  | Deletes tasks. No error if non-existant.           |
| UpdateTask | [UpdateTaskRequest]() | [UpdateTaskRequest]()  | Updates a task. Returns error if UUID does not exist. Can change an existing task's UUID. |

### Batch Service
| RPC | Input | Output | Description |
| --- | ----- | ------ | ----------- |
| CreateBatch | [CreateBatchRequest]() | [CreateBatchResponse]() | Creates a Batch. Returns error on ID conflicts. |
| ReportBatch | [ReportBatchRequest]() | [ReportBatchResponse]() | Generates Batch Report. Returns error if non-existant. |
| UpdateBatch | [UpdateBatchRequest]() | [UpdateBatchResponse]() | Updates a Batch. Returns error if non-existant. |
| DeleteBatch | [DeleteBatchRequest]() | [DeleteBatchResponse]() | Deletes a Batch. Returns error if ID is 0       |

### Time Service
| RPC | Input | Output | Description |
| --- | ----- | ------ | ----------- |
| GetTime | [GetTimeRequest]() | [GetTimeResponse()] | Returns current NTP server time. TODO: account for roundtrip |
