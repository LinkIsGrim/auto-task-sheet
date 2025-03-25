import * as jspb from 'google-protobuf'

import * as google_protobuf_timestamp_pb from 'google-protobuf/google/protobuf/timestamp_pb'; // proto import: "google/protobuf/timestamp.proto"
import * as google_protobuf_duration_pb from 'google-protobuf/google/protobuf/duration_pb'; // proto import: "google/protobuf/duration.proto"


export class BatchData extends jspb.Message {
  getId(): number;
  setId(value: number): BatchData;

  getTasksList(): Array<string>;
  setTasksList(value: Array<string>): BatchData;
  clearTasksList(): BatchData;
  addTasks(value: string, index?: number): BatchData;

  getWindow(): google_protobuf_duration_pb.Duration | undefined;
  setWindow(value?: google_protobuf_duration_pb.Duration): BatchData;
  hasWindow(): boolean;
  clearWindow(): BatchData;

  getTimeDeliveryStart(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setTimeDeliveryStart(value?: google_protobuf_timestamp_pb.Timestamp): BatchData;
  hasTimeDeliveryStart(): boolean;
  clearTimeDeliveryStart(): BatchData;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): BatchData.AsObject;
  static toObject(includeInstance: boolean, msg: BatchData): BatchData.AsObject;
  static serializeBinaryToWriter(message: BatchData, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): BatchData;
  static deserializeBinaryFromReader(message: BatchData, reader: jspb.BinaryReader): BatchData;
}

export namespace BatchData {
  export type AsObject = {
    id: number,
    tasksList: Array<string>,
    window?: google_protobuf_duration_pb.Duration.AsObject,
    timeDeliveryStart?: google_protobuf_timestamp_pb.Timestamp.AsObject,
  }

  export enum WindowCase { 
    _WINDOW_NOT_SET = 0,
    WINDOW = 3,
  }

  export enum TimeDeliveryStartCase { 
    _TIME_DELIVERY_START_NOT_SET = 0,
    TIME_DELIVERY_START = 4,
  }
}

export class CreateBatchRequest extends jspb.Message {
  getData(): BatchData | undefined;
  setData(value?: BatchData): CreateBatchRequest;
  hasData(): boolean;
  clearData(): CreateBatchRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): CreateBatchRequest.AsObject;
  static toObject(includeInstance: boolean, msg: CreateBatchRequest): CreateBatchRequest.AsObject;
  static serializeBinaryToWriter(message: CreateBatchRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): CreateBatchRequest;
  static deserializeBinaryFromReader(message: CreateBatchRequest, reader: jspb.BinaryReader): CreateBatchRequest;
}

export namespace CreateBatchRequest {
  export type AsObject = {
    data?: BatchData.AsObject,
  }
}

export class CreateBatchResponse extends jspb.Message {
  getData(): BatchData | undefined;
  setData(value?: BatchData): CreateBatchResponse;
  hasData(): boolean;
  clearData(): CreateBatchResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): CreateBatchResponse.AsObject;
  static toObject(includeInstance: boolean, msg: CreateBatchResponse): CreateBatchResponse.AsObject;
  static serializeBinaryToWriter(message: CreateBatchResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): CreateBatchResponse;
  static deserializeBinaryFromReader(message: CreateBatchResponse, reader: jspb.BinaryReader): CreateBatchResponse;
}

export namespace CreateBatchResponse {
  export type AsObject = {
    data?: BatchData.AsObject,
  }
}

export class GetBatchRequest extends jspb.Message {
  getId(): number;
  setId(value: number): GetBatchRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): GetBatchRequest.AsObject;
  static toObject(includeInstance: boolean, msg: GetBatchRequest): GetBatchRequest.AsObject;
  static serializeBinaryToWriter(message: GetBatchRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): GetBatchRequest;
  static deserializeBinaryFromReader(message: GetBatchRequest, reader: jspb.BinaryReader): GetBatchRequest;
}

export namespace GetBatchRequest {
  export type AsObject = {
    id: number,
  }
}

export class GetBatchResponse extends jspb.Message {
  getData(): BatchData | undefined;
  setData(value?: BatchData): GetBatchResponse;
  hasData(): boolean;
  clearData(): GetBatchResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): GetBatchResponse.AsObject;
  static toObject(includeInstance: boolean, msg: GetBatchResponse): GetBatchResponse.AsObject;
  static serializeBinaryToWriter(message: GetBatchResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): GetBatchResponse;
  static deserializeBinaryFromReader(message: GetBatchResponse, reader: jspb.BinaryReader): GetBatchResponse;
}

export namespace GetBatchResponse {
  export type AsObject = {
    data?: BatchData.AsObject,
  }
}

export class DeleteBatchRequest extends jspb.Message {
  getId(): number;
  setId(value: number): DeleteBatchRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): DeleteBatchRequest.AsObject;
  static toObject(includeInstance: boolean, msg: DeleteBatchRequest): DeleteBatchRequest.AsObject;
  static serializeBinaryToWriter(message: DeleteBatchRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): DeleteBatchRequest;
  static deserializeBinaryFromReader(message: DeleteBatchRequest, reader: jspb.BinaryReader): DeleteBatchRequest;
}

export namespace DeleteBatchRequest {
  export type AsObject = {
    id: number,
  }
}

export class DeleteBatchResponse extends jspb.Message {
  getData(): BatchData | undefined;
  setData(value?: BatchData): DeleteBatchResponse;
  hasData(): boolean;
  clearData(): DeleteBatchResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): DeleteBatchResponse.AsObject;
  static toObject(includeInstance: boolean, msg: DeleteBatchResponse): DeleteBatchResponse.AsObject;
  static serializeBinaryToWriter(message: DeleteBatchResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): DeleteBatchResponse;
  static deserializeBinaryFromReader(message: DeleteBatchResponse, reader: jspb.BinaryReader): DeleteBatchResponse;
}

export namespace DeleteBatchResponse {
  export type AsObject = {
    data?: BatchData.AsObject,
  }
}

export class UpdateBatchRequest extends jspb.Message {
  getId(): number;
  setId(value: number): UpdateBatchRequest;

  getData(): BatchData | undefined;
  setData(value?: BatchData): UpdateBatchRequest;
  hasData(): boolean;
  clearData(): UpdateBatchRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): UpdateBatchRequest.AsObject;
  static toObject(includeInstance: boolean, msg: UpdateBatchRequest): UpdateBatchRequest.AsObject;
  static serializeBinaryToWriter(message: UpdateBatchRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): UpdateBatchRequest;
  static deserializeBinaryFromReader(message: UpdateBatchRequest, reader: jspb.BinaryReader): UpdateBatchRequest;
}

export namespace UpdateBatchRequest {
  export type AsObject = {
    id: number,
    data?: BatchData.AsObject,
  }
}

export class UpdateBatchResponse extends jspb.Message {
  getData(): BatchData | undefined;
  setData(value?: BatchData): UpdateBatchResponse;
  hasData(): boolean;
  clearData(): UpdateBatchResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): UpdateBatchResponse.AsObject;
  static toObject(includeInstance: boolean, msg: UpdateBatchResponse): UpdateBatchResponse.AsObject;
  static serializeBinaryToWriter(message: UpdateBatchResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): UpdateBatchResponse;
  static deserializeBinaryFromReader(message: UpdateBatchResponse, reader: jspb.BinaryReader): UpdateBatchResponse;
}

export namespace UpdateBatchResponse {
  export type AsObject = {
    data?: BatchData.AsObject,
  }
}

export class ListBatchesRequest extends jspb.Message {
  getHasOpenTasks(): boolean;
  setHasOpenTasks(value: boolean): ListBatchesRequest;
  hasHasOpenTasks(): boolean;
  clearHasOpenTasks(): ListBatchesRequest;

  getHasClosedTasks(): boolean;
  setHasClosedTasks(value: boolean): ListBatchesRequest;
  hasHasClosedTasks(): boolean;
  clearHasClosedTasks(): ListBatchesRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): ListBatchesRequest.AsObject;
  static toObject(includeInstance: boolean, msg: ListBatchesRequest): ListBatchesRequest.AsObject;
  static serializeBinaryToWriter(message: ListBatchesRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): ListBatchesRequest;
  static deserializeBinaryFromReader(message: ListBatchesRequest, reader: jspb.BinaryReader): ListBatchesRequest;
}

export namespace ListBatchesRequest {
  export type AsObject = {
    hasOpenTasks?: boolean,
    hasClosedTasks?: boolean,
  }

  export enum HasOpenTasksCase { 
    _HAS_OPEN_TASKS_NOT_SET = 0,
    HAS_OPEN_TASKS = 1,
  }

  export enum HasClosedTasksCase { 
    _HAS_CLOSED_TASKS_NOT_SET = 0,
    HAS_CLOSED_TASKS = 2,
  }
}

export class ListBatchesResponse extends jspb.Message {
  getBatchesList(): Array<BatchData>;
  setBatchesList(value: Array<BatchData>): ListBatchesResponse;
  clearBatchesList(): ListBatchesResponse;
  addBatches(value?: BatchData, index?: number): BatchData;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): ListBatchesResponse.AsObject;
  static toObject(includeInstance: boolean, msg: ListBatchesResponse): ListBatchesResponse.AsObject;
  static serializeBinaryToWriter(message: ListBatchesResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): ListBatchesResponse;
  static deserializeBinaryFromReader(message: ListBatchesResponse, reader: jspb.BinaryReader): ListBatchesResponse;
}

export namespace ListBatchesResponse {
  export type AsObject = {
    batchesList: Array<BatchData.AsObject>,
  }
}

export class ReportBatchRequest extends jspb.Message {
  getId(): number;
  setId(value: number): ReportBatchRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): ReportBatchRequest.AsObject;
  static toObject(includeInstance: boolean, msg: ReportBatchRequest): ReportBatchRequest.AsObject;
  static serializeBinaryToWriter(message: ReportBatchRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): ReportBatchRequest;
  static deserializeBinaryFromReader(message: ReportBatchRequest, reader: jspb.BinaryReader): ReportBatchRequest;
}

export namespace ReportBatchRequest {
  export type AsObject = {
    id: number,
  }
}

export class ReportBatchResponse extends jspb.Message {
  getData(): BatchData | undefined;
  setData(value?: BatchData): ReportBatchResponse;
  hasData(): boolean;
  clearData(): ReportBatchResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): ReportBatchResponse.AsObject;
  static toObject(includeInstance: boolean, msg: ReportBatchResponse): ReportBatchResponse.AsObject;
  static serializeBinaryToWriter(message: ReportBatchResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): ReportBatchResponse;
  static deserializeBinaryFromReader(message: ReportBatchResponse, reader: jspb.BinaryReader): ReportBatchResponse;
}

export namespace ReportBatchResponse {
  export type AsObject = {
    data?: BatchData.AsObject,
  }
}

