# Protocol Documentation
<a name="top"></a>

## Table of Contents

- [task-sheet/v1/batch.proto](#task-sheet_v1_batch-proto)
    - [BatchData](#batchpb-v1-BatchData)
    - [CreateBatchRequest](#batchpb-v1-CreateBatchRequest)
    - [CreateBatchResponse](#batchpb-v1-CreateBatchResponse)
    - [DeleteBatchRequest](#batchpb-v1-DeleteBatchRequest)
    - [DeleteBatchResponse](#batchpb-v1-DeleteBatchResponse)
    - [GetBatchRequest](#batchpb-v1-GetBatchRequest)
    - [GetBatchResponse](#batchpb-v1-GetBatchResponse)
    - [ListBatchesRequest](#batchpb-v1-ListBatchesRequest)
    - [ListBatchesResponse](#batchpb-v1-ListBatchesResponse)
    - [ReportBatchRequest](#batchpb-v1-ReportBatchRequest)
    - [ReportBatchResponse](#batchpb-v1-ReportBatchResponse)
    - [UpdateBatchRequest](#batchpb-v1-UpdateBatchRequest)
    - [UpdateBatchResponse](#batchpb-v1-UpdateBatchResponse)
  
    - [BatchService](#batchpb-v1-BatchService)
  
- [task-sheet/v1/task.proto](#task-sheet_v1_task-proto)
    - [CreateTaskRequest](#taskpb-v1-CreateTaskRequest)
    - [CreateTaskResponse](#taskpb-v1-CreateTaskResponse)
    - [DeleteTaskRequest](#taskpb-v1-DeleteTaskRequest)
    - [DeleteTaskResponse](#taskpb-v1-DeleteTaskResponse)
    - [GetTaskRequest](#taskpb-v1-GetTaskRequest)
    - [GetTaskResponse](#taskpb-v1-GetTaskResponse)
    - [ListTasksRequest](#taskpb-v1-ListTasksRequest)
    - [ListTasksResponse](#taskpb-v1-ListTasksResponse)
    - [TaskData](#taskpb-v1-TaskData)
    - [TaskData.InfoEntry](#taskpb-v1-TaskData-InfoEntry)
    - [TaskData.ScoringEntry](#taskpb-v1-TaskData-ScoringEntry)
    - [UpdateTaskRequest](#taskpb-v1-UpdateTaskRequest)
    - [UpdateTaskResponse](#taskpb-v1-UpdateTaskResponse)
  
    - [TaskService](#taskpb-v1-TaskService)
  
- [task-sheet/v1/time.proto](#task-sheet_v1_time-proto)
    - [GetTimeRequest](#timepb-v1-GetTimeRequest)
    - [GetTimeResponse](#timepb-v1-GetTimeResponse)
  
    - [TimeService](#timepb-v1-TimeService)
  
- [Scalar Value Types](#scalar-value-types)



<a name="task-sheet_v1_batch-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## task-sheet/v1/batch.proto



<a name="batchpb-v1-BatchData"></a>

### BatchData



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| tasks | [string](#string) | repeated |  |
| window | [google.protobuf.Duration](#google-protobuf-Duration) | optional |  |
| time_delivery_start | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |






<a name="batchpb-v1-CreateBatchRequest"></a>

### CreateBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |






<a name="batchpb-v1-CreateBatchResponse"></a>

### CreateBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |






<a name="batchpb-v1-DeleteBatchRequest"></a>

### DeleteBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |






<a name="batchpb-v1-DeleteBatchResponse"></a>

### DeleteBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |






<a name="batchpb-v1-GetBatchRequest"></a>

### GetBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |






<a name="batchpb-v1-GetBatchResponse"></a>

### GetBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |






<a name="batchpb-v1-ListBatchesRequest"></a>

### ListBatchesRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| has_open_tasks | [bool](#bool) | optional |  |
| has_closed_tasks | [bool](#bool) | optional |  |






<a name="batchpb-v1-ListBatchesResponse"></a>

### ListBatchesResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| batches | [BatchData](#batchpb-v1-BatchData) | repeated |  |






<a name="batchpb-v1-ReportBatchRequest"></a>

### ReportBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |






<a name="batchpb-v1-ReportBatchResponse"></a>

### ReportBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |






<a name="batchpb-v1-UpdateBatchRequest"></a>

### UpdateBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |






<a name="batchpb-v1-UpdateBatchResponse"></a>

### UpdateBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-v1-BatchData) |  |  |





 

 

 


<a name="batchpb-v1-BatchService"></a>

### BatchService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| CreateBatch | [CreateBatchRequest](#batchpb-v1-CreateBatchRequest) | [CreateBatchResponse](#batchpb-v1-CreateBatchResponse) |  |
| GetBatch | [GetBatchRequest](#batchpb-v1-GetBatchRequest) | [GetBatchResponse](#batchpb-v1-GetBatchResponse) |  |
| ListBatches | [ListBatchesRequest](#batchpb-v1-ListBatchesRequest) | [ListBatchesResponse](#batchpb-v1-ListBatchesResponse) |  |
| UpdateBatch | [UpdateBatchRequest](#batchpb-v1-UpdateBatchRequest) | [UpdateBatchResponse](#batchpb-v1-UpdateBatchResponse) |  |
| DeleteBatch | [DeleteBatchRequest](#batchpb-v1-DeleteBatchRequest) | [DeleteBatchResponse](#batchpb-v1-DeleteBatchResponse) |  |
| ReportBatch | [ReportBatchRequest](#batchpb-v1-ReportBatchRequest) | [ReportBatchResponse](#batchpb-v1-ReportBatchResponse) |  |

 



<a name="task-sheet_v1_task-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## task-sheet/v1/task.proto



<a name="taskpb-v1-CreateTaskRequest"></a>

### CreateTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-v1-TaskData) |  |  |






<a name="taskpb-v1-CreateTaskResponse"></a>

### CreateTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-v1-TaskData) |  |  |






<a name="taskpb-v1-DeleteTaskRequest"></a>

### DeleteTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |






<a name="taskpb-v1-DeleteTaskResponse"></a>

### DeleteTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-v1-TaskData) |  |  |






<a name="taskpb-v1-GetTaskRequest"></a>

### GetTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |






<a name="taskpb-v1-GetTaskResponse"></a>

### GetTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |
| task | [TaskData](#taskpb-v1-TaskData) |  |  |






<a name="taskpb-v1-ListTasksRequest"></a>

### ListTasksRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| with_title_regex | [string](#string) | optional |  |
| with_number_from_to | [uint32](#uint32) | repeated |  |
| with_sector_regex | [string](#string) | optional |  |
| with_batch_from_to | [uint32](#uint32) | repeated |  |
| has_file | [bool](#bool) | optional |  |
| since_time | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| until_time | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |






<a name="taskpb-v1-ListTasksResponse"></a>

### ListTasksResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| tasks | [TaskData](#taskpb-v1-TaskData) | repeated |  |






<a name="taskpb-v1-TaskData"></a>

### TaskData
TaskData represents typical data expected of a Task


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  | If empty, will be generated by the API server. Should be empty on task creation via Web UI. |
| title | [string](#string) |  |  |
| number | [uint32](#uint32) |  |  |
| batch | [uint32](#uint32) |  |  |
| max_points | [uint32](#uint32) |  |  |
| sector | [string](#string) | optional |  |
| scoring | [TaskData.ScoringEntry](#taskpb-v1-TaskData-ScoringEntry) | repeated |  |
| raw_file_content | [bytes](#bytes) | optional |  |
| time_created | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| time_delivery_start | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| time_delivery_end | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| info | [TaskData.InfoEntry](#taskpb-v1-TaskData-InfoEntry) | repeated | info is a key:value pair of additional properties |






<a name="taskpb-v1-TaskData-InfoEntry"></a>

### TaskData.InfoEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="taskpb-v1-TaskData-ScoringEntry"></a>

### TaskData.ScoringEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [uint32](#uint32) |  |  |






<a name="taskpb-v1-UpdateTaskRequest"></a>

### UpdateTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |
| task | [TaskData](#taskpb-v1-TaskData) |  |  |






<a name="taskpb-v1-UpdateTaskResponse"></a>

### UpdateTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-v1-TaskData) |  |  |





 

 

 


<a name="taskpb-v1-TaskService"></a>

### TaskService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| CreateTask | [CreateTaskRequest](#taskpb-v1-CreateTaskRequest) | [CreateTaskResponse](#taskpb-v1-CreateTaskResponse) |  |
| DeleteTask | [DeleteTaskRequest](#taskpb-v1-DeleteTaskRequest) | [DeleteTaskResponse](#taskpb-v1-DeleteTaskResponse) |  |
| GetTask | [GetTaskRequest](#taskpb-v1-GetTaskRequest) | [GetTaskResponse](#taskpb-v1-GetTaskResponse) |  |
| ListTasks | [ListTasksRequest](#taskpb-v1-ListTasksRequest) | [ListTasksResponse](#taskpb-v1-ListTasksResponse) |  |
| UpdateTask | [UpdateTaskRequest](#taskpb-v1-UpdateTaskRequest) | [UpdateTaskResponse](#taskpb-v1-UpdateTaskResponse) |  |

 



<a name="task-sheet_v1_time-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## task-sheet/v1/time.proto



<a name="timepb-v1-GetTimeRequest"></a>

### GetTimeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| client_request_time | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  |  |






<a name="timepb-v1-GetTimeResponse"></a>

### GetTimeResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| client_set_time | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  |  |





 

 

 


<a name="timepb-v1-TimeService"></a>

### TimeService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| GetTime | [GetTimeRequest](#timepb-v1-GetTimeRequest) | [GetTimeResponse](#timepb-v1-GetTimeResponse) |  |

 



## Scalar Value Types

| .proto Type | Notes | C++ | Java | Python | Go | C# | PHP | Ruby |
| ----------- | ----- | --- | ---- | ------ | -- | -- | --- | ---- |
| <a name="double" /> double |  | double | double | float | float64 | double | float | Float |
| <a name="float" /> float |  | float | float | float | float32 | float | float | Float |
| <a name="int32" /> int32 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint32 instead. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="int64" /> int64 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint64 instead. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="uint32" /> uint32 | Uses variable-length encoding. | uint32 | int | int/long | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="uint64" /> uint64 | Uses variable-length encoding. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum or Fixnum (as required) |
| <a name="sint32" /> sint32 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int32s. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sint64" /> sint64 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int64s. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="fixed32" /> fixed32 | Always four bytes. More efficient than uint32 if values are often greater than 2^28. | uint32 | int | int | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="fixed64" /> fixed64 | Always eight bytes. More efficient than uint64 if values are often greater than 2^56. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum |
| <a name="sfixed32" /> sfixed32 | Always four bytes. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sfixed64" /> sfixed64 | Always eight bytes. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="bool" /> bool |  | bool | boolean | boolean | bool | bool | boolean | TrueClass/FalseClass |
| <a name="string" /> string | A string must always contain UTF-8 encoded or 7-bit ASCII text. | string | String | str/unicode | string | string | string | String (UTF-8) |
| <a name="bytes" /> bytes | May contain any arbitrary sequence of bytes. | string | ByteString | str | []byte | ByteString | string | String (ASCII-8BIT) |

