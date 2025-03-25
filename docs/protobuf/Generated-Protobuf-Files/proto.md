# Protocol Documentation
<a name="top"></a>

## Table of Contents

- [task-sheet/v1/batch.proto](#task-sheet_v1_batch-proto)
    - [BatchData](#batchpb-BatchData)
    - [CreateBatchRequest](#batchpb-CreateBatchRequest)
    - [CreateBatchResponse](#batchpb-CreateBatchResponse)
    - [DeleteBatchRequest](#batchpb-DeleteBatchRequest)
    - [DeleteBatchResponse](#batchpb-DeleteBatchResponse)
    - [GetBatchRequest](#batchpb-GetBatchRequest)
    - [GetBatchResponse](#batchpb-GetBatchResponse)
    - [ListBachesRequest](#batchpb-ListBachesRequest)
    - [ListBatchesResponse](#batchpb-ListBatchesResponse)
    - [ReportBatchRequest](#batchpb-ReportBatchRequest)
    - [ReportBatchResponse](#batchpb-ReportBatchResponse)
    - [UpdateBatchRequest](#batchpb-UpdateBatchRequest)
    - [UpdateBatchResponse](#batchpb-UpdateBatchResponse)
  
    - [BatchService](#batchpb-BatchService)
  
- [task-sheet/v1/task.proto](#task-sheet_v1_task-proto)
    - [CreateTaskRequest](#taskpb-CreateTaskRequest)
    - [CreateTaskResponse](#taskpb-CreateTaskResponse)
    - [DeleteTaskRequest](#taskpb-DeleteTaskRequest)
    - [DeleteTaskResponse](#taskpb-DeleteTaskResponse)
    - [GetTaskRequest](#taskpb-GetTaskRequest)
    - [GetTaskResponse](#taskpb-GetTaskResponse)
    - [ListTasksRequest](#taskpb-ListTasksRequest)
    - [ListTasksResponse](#taskpb-ListTasksResponse)
    - [TaskData](#taskpb-TaskData)
    - [TaskData.InfoEntry](#taskpb-TaskData-InfoEntry)
    - [TaskData.ScoringEntry](#taskpb-TaskData-ScoringEntry)
    - [UpdateTaskRequest](#taskpb-UpdateTaskRequest)
    - [UpdateTaskResponse](#taskpb-UpdateTaskResponse)
  
    - [TaskService](#taskpb-TaskService)
  
- [task-sheet/v1/time.proto](#task-sheet_v1_time-proto)
    - [GetTimeRequest](#timepb-GetTimeRequest)
    - [GetTimeResponse](#timepb-GetTimeResponse)
  
    - [TimeService](#timepb-TimeService)
  
- [Scalar Value Types](#scalar-value-types)



<a name="task-sheet_v1_batch-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## task-sheet/v1/batch.proto



<a name="batchpb-BatchData"></a>

### BatchData



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| tasks | [string](#string) | repeated |  |
| window | [google.protobuf.Duration](#google-protobuf-Duration) | optional |  |
| time_delivery_start | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |






<a name="batchpb-CreateBatchRequest"></a>

### CreateBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-BatchData) |  |  |






<a name="batchpb-CreateBatchResponse"></a>

### CreateBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-BatchData) |  |  |






<a name="batchpb-DeleteBatchRequest"></a>

### DeleteBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |






<a name="batchpb-DeleteBatchResponse"></a>

### DeleteBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-BatchData) |  |  |






<a name="batchpb-GetBatchRequest"></a>

### GetBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |






<a name="batchpb-GetBatchResponse"></a>

### GetBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-BatchData) |  |  |






<a name="batchpb-ListBachesRequest"></a>

### ListBachesRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| has_open_tasks | [bool](#bool) | optional |  |
| has_closed_tasks | [bool](#bool) | optional |  |






<a name="batchpb-ListBatchesResponse"></a>

### ListBatchesResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| batches | [BatchData](#batchpb-BatchData) | repeated |  |






<a name="batchpb-ReportBatchRequest"></a>

### ReportBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |






<a name="batchpb-ReportBatchResponse"></a>

### ReportBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-BatchData) |  |  |






<a name="batchpb-UpdateBatchRequest"></a>

### UpdateBatchRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [uint32](#uint32) |  |  |
| data | [BatchData](#batchpb-BatchData) |  |  |






<a name="batchpb-UpdateBatchResponse"></a>

### UpdateBatchResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [BatchData](#batchpb-BatchData) |  |  |





 

 

 


<a name="batchpb-BatchService"></a>

### BatchService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| CreateBatch | [CreateBatchRequest](#batchpb-CreateBatchRequest) | [CreateBatchResponse](#batchpb-CreateBatchResponse) |  |
| GetBatch | [GetBatchRequest](#batchpb-GetBatchRequest) | [GetBatchResponse](#batchpb-GetBatchResponse) |  |
| ListBatches | [ListBachesRequest](#batchpb-ListBachesRequest) | [ListBatchesResponse](#batchpb-ListBatchesResponse) |  |
| UpdateBatch | [UpdateBatchRequest](#batchpb-UpdateBatchRequest) | [UpdateBatchResponse](#batchpb-UpdateBatchResponse) |  |
| DeleteBatch | [DeleteBatchRequest](#batchpb-DeleteBatchRequest) | [DeleteBatchResponse](#batchpb-DeleteBatchResponse) |  |
| ReportBatch | [ReportBatchRequest](#batchpb-ReportBatchRequest) | [ReportBatchResponse](#batchpb-ReportBatchResponse) |  |

 



<a name="task-sheet_v1_task-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## task-sheet/v1/task.proto



<a name="taskpb-CreateTaskRequest"></a>

### CreateTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-TaskData) |  |  |






<a name="taskpb-CreateTaskResponse"></a>

### CreateTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-TaskData) |  |  |






<a name="taskpb-DeleteTaskRequest"></a>

### DeleteTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |






<a name="taskpb-DeleteTaskResponse"></a>

### DeleteTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-TaskData) |  |  |






<a name="taskpb-GetTaskRequest"></a>

### GetTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |






<a name="taskpb-GetTaskResponse"></a>

### GetTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |
| task | [TaskData](#taskpb-TaskData) |  |  |






<a name="taskpb-ListTasksRequest"></a>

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






<a name="taskpb-ListTasksResponse"></a>

### ListTasksResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| tasks | [TaskData](#taskpb-TaskData) | repeated |  |






<a name="taskpb-TaskData"></a>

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
| scoring | [TaskData.ScoringEntry](#taskpb-TaskData-ScoringEntry) | repeated |  |
| raw_file_content | [bytes](#bytes) | optional |  |
| time_created | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| time_delivery_start | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| time_delivery_end | [google.protobuf.Timestamp](#google-protobuf-Timestamp) | optional |  |
| info | [TaskData.InfoEntry](#taskpb-TaskData-InfoEntry) | repeated | info is a key:value pair of additional properties |






<a name="taskpb-TaskData-InfoEntry"></a>

### TaskData.InfoEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="taskpb-TaskData-ScoringEntry"></a>

### TaskData.ScoringEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [uint32](#uint32) |  |  |






<a name="taskpb-UpdateTaskRequest"></a>

### UpdateTaskRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| uuid | [string](#string) |  |  |
| task | [TaskData](#taskpb-TaskData) |  |  |






<a name="taskpb-UpdateTaskResponse"></a>

### UpdateTaskResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| task | [TaskData](#taskpb-TaskData) |  |  |





 

 

 


<a name="taskpb-TaskService"></a>

### TaskService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| CreateTask | [CreateTaskRequest](#taskpb-CreateTaskRequest) | [CreateTaskResponse](#taskpb-CreateTaskResponse) |  |
| DeleteTask | [DeleteTaskRequest](#taskpb-DeleteTaskRequest) | [DeleteTaskResponse](#taskpb-DeleteTaskResponse) |  |
| GetTask | [GetTaskRequest](#taskpb-GetTaskRequest) | [GetTaskResponse](#taskpb-GetTaskResponse) |  |
| ListTasks | [ListTasksRequest](#taskpb-ListTasksRequest) | [ListTasksResponse](#taskpb-ListTasksResponse) |  |
| UpdateTask | [UpdateTaskRequest](#taskpb-UpdateTaskRequest) | [UpdateTaskResponse](#taskpb-UpdateTaskResponse) |  |

 



<a name="task-sheet_v1_time-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## task-sheet/v1/time.proto



<a name="timepb-GetTimeRequest"></a>

### GetTimeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| client_request_time | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  |  |






<a name="timepb-GetTimeResponse"></a>

### GetTimeResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| client_set_time | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  |  |





 

 

 


<a name="timepb-TimeService"></a>

### TimeService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| GetTime | [GetTimeRequest](#timepb-GetTimeRequest) | [GetTimeResponse](#timepb-GetTimeResponse) |  |

 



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

