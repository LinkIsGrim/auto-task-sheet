import * as jspb from 'google-protobuf'

import * as google_protobuf_timestamp_pb from 'google-protobuf/google/protobuf/timestamp_pb'; // proto import: "google/protobuf/timestamp.proto"


export class TaskData extends jspb.Message {
  getUuid(): string;
  setUuid(value: string): TaskData;

  getTitle(): string;
  setTitle(value: string): TaskData;

  getNumber(): number;
  setNumber(value: number): TaskData;

  getBatch(): number;
  setBatch(value: number): TaskData;

  getMaxPoints(): number;
  setMaxPoints(value: number): TaskData;

  getSector(): string;
  setSector(value: string): TaskData;
  hasSector(): boolean;
  clearSector(): TaskData;

  getScoringMap(): jspb.Map<string, number>;
  clearScoringMap(): TaskData;

  getRawFileContent(): Uint8Array | string;
  getRawFileContent_asU8(): Uint8Array;
  getRawFileContent_asB64(): string;
  setRawFileContent(value: Uint8Array | string): TaskData;
  hasRawFileContent(): boolean;
  clearRawFileContent(): TaskData;

  getTimeCreated(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setTimeCreated(value?: google_protobuf_timestamp_pb.Timestamp): TaskData;
  hasTimeCreated(): boolean;
  clearTimeCreated(): TaskData;

  getTimeDeliveryStart(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setTimeDeliveryStart(value?: google_protobuf_timestamp_pb.Timestamp): TaskData;
  hasTimeDeliveryStart(): boolean;
  clearTimeDeliveryStart(): TaskData;

  getTimeDeliveryEnd(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setTimeDeliveryEnd(value?: google_protobuf_timestamp_pb.Timestamp): TaskData;
  hasTimeDeliveryEnd(): boolean;
  clearTimeDeliveryEnd(): TaskData;

  getInfoMap(): jspb.Map<string, string>;
  clearInfoMap(): TaskData;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): TaskData.AsObject;
  static toObject(includeInstance: boolean, msg: TaskData): TaskData.AsObject;
  static serializeBinaryToWriter(message: TaskData, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): TaskData;
  static deserializeBinaryFromReader(message: TaskData, reader: jspb.BinaryReader): TaskData;
}

export namespace TaskData {
  export type AsObject = {
    uuid: string,
    title: string,
    number: number,
    batch: number,
    maxPoints: number,
    sector?: string,
    scoringMap: Array<[string, number]>,
    rawFileContent?: Uint8Array | string,
    timeCreated?: google_protobuf_timestamp_pb.Timestamp.AsObject,
    timeDeliveryStart?: google_protobuf_timestamp_pb.Timestamp.AsObject,
    timeDeliveryEnd?: google_protobuf_timestamp_pb.Timestamp.AsObject,
    infoMap: Array<[string, string]>,
  }

  export enum SectorCase { 
    _SECTOR_NOT_SET = 0,
    SECTOR = 6,
  }

  export enum RawFileContentCase { 
    _RAW_FILE_CONTENT_NOT_SET = 0,
    RAW_FILE_CONTENT = 8,
  }

  export enum TimeCreatedCase { 
    _TIME_CREATED_NOT_SET = 0,
    TIME_CREATED = 9,
  }

  export enum TimeDeliveryStartCase { 
    _TIME_DELIVERY_START_NOT_SET = 0,
    TIME_DELIVERY_START = 10,
  }

  export enum TimeDeliveryEndCase { 
    _TIME_DELIVERY_END_NOT_SET = 0,
    TIME_DELIVERY_END = 11,
  }
}

export class CreateTaskRequest extends jspb.Message {
  getTask(): TaskData | undefined;
  setTask(value?: TaskData): CreateTaskRequest;
  hasTask(): boolean;
  clearTask(): CreateTaskRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): CreateTaskRequest.AsObject;
  static toObject(includeInstance: boolean, msg: CreateTaskRequest): CreateTaskRequest.AsObject;
  static serializeBinaryToWriter(message: CreateTaskRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): CreateTaskRequest;
  static deserializeBinaryFromReader(message: CreateTaskRequest, reader: jspb.BinaryReader): CreateTaskRequest;
}

export namespace CreateTaskRequest {
  export type AsObject = {
    task?: TaskData.AsObject,
  }
}

export class CreateTaskResponse extends jspb.Message {
  getTask(): TaskData | undefined;
  setTask(value?: TaskData): CreateTaskResponse;
  hasTask(): boolean;
  clearTask(): CreateTaskResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): CreateTaskResponse.AsObject;
  static toObject(includeInstance: boolean, msg: CreateTaskResponse): CreateTaskResponse.AsObject;
  static serializeBinaryToWriter(message: CreateTaskResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): CreateTaskResponse;
  static deserializeBinaryFromReader(message: CreateTaskResponse, reader: jspb.BinaryReader): CreateTaskResponse;
}

export namespace CreateTaskResponse {
  export type AsObject = {
    task?: TaskData.AsObject,
  }
}

export class UpdateTaskRequest extends jspb.Message {
  getUuid(): string;
  setUuid(value: string): UpdateTaskRequest;

  getTask(): TaskData | undefined;
  setTask(value?: TaskData): UpdateTaskRequest;
  hasTask(): boolean;
  clearTask(): UpdateTaskRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): UpdateTaskRequest.AsObject;
  static toObject(includeInstance: boolean, msg: UpdateTaskRequest): UpdateTaskRequest.AsObject;
  static serializeBinaryToWriter(message: UpdateTaskRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): UpdateTaskRequest;
  static deserializeBinaryFromReader(message: UpdateTaskRequest, reader: jspb.BinaryReader): UpdateTaskRequest;
}

export namespace UpdateTaskRequest {
  export type AsObject = {
    uuid: string,
    task?: TaskData.AsObject,
  }
}

export class UpdateTaskResponse extends jspb.Message {
  getTask(): TaskData | undefined;
  setTask(value?: TaskData): UpdateTaskResponse;
  hasTask(): boolean;
  clearTask(): UpdateTaskResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): UpdateTaskResponse.AsObject;
  static toObject(includeInstance: boolean, msg: UpdateTaskResponse): UpdateTaskResponse.AsObject;
  static serializeBinaryToWriter(message: UpdateTaskResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): UpdateTaskResponse;
  static deserializeBinaryFromReader(message: UpdateTaskResponse, reader: jspb.BinaryReader): UpdateTaskResponse;
}

export namespace UpdateTaskResponse {
  export type AsObject = {
    task?: TaskData.AsObject,
  }
}

export class GetTaskRequest extends jspb.Message {
  getUuid(): string;
  setUuid(value: string): GetTaskRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): GetTaskRequest.AsObject;
  static toObject(includeInstance: boolean, msg: GetTaskRequest): GetTaskRequest.AsObject;
  static serializeBinaryToWriter(message: GetTaskRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): GetTaskRequest;
  static deserializeBinaryFromReader(message: GetTaskRequest, reader: jspb.BinaryReader): GetTaskRequest;
}

export namespace GetTaskRequest {
  export type AsObject = {
    uuid: string,
  }
}

export class GetTaskResponse extends jspb.Message {
  getUuid(): string;
  setUuid(value: string): GetTaskResponse;

  getTask(): TaskData | undefined;
  setTask(value?: TaskData): GetTaskResponse;
  hasTask(): boolean;
  clearTask(): GetTaskResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): GetTaskResponse.AsObject;
  static toObject(includeInstance: boolean, msg: GetTaskResponse): GetTaskResponse.AsObject;
  static serializeBinaryToWriter(message: GetTaskResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): GetTaskResponse;
  static deserializeBinaryFromReader(message: GetTaskResponse, reader: jspb.BinaryReader): GetTaskResponse;
}

export namespace GetTaskResponse {
  export type AsObject = {
    uuid: string,
    task?: TaskData.AsObject,
  }
}

export class ListTasksRequest extends jspb.Message {
  getWithTitleRegex(): string;
  setWithTitleRegex(value: string): ListTasksRequest;
  hasWithTitleRegex(): boolean;
  clearWithTitleRegex(): ListTasksRequest;

  getWithNumberFromToList(): Array<number>;
  setWithNumberFromToList(value: Array<number>): ListTasksRequest;
  clearWithNumberFromToList(): ListTasksRequest;
  addWithNumberFromTo(value: number, index?: number): ListTasksRequest;

  getWithSectorRegex(): string;
  setWithSectorRegex(value: string): ListTasksRequest;
  hasWithSectorRegex(): boolean;
  clearWithSectorRegex(): ListTasksRequest;

  getWithBatchFromToList(): Array<number>;
  setWithBatchFromToList(value: Array<number>): ListTasksRequest;
  clearWithBatchFromToList(): ListTasksRequest;
  addWithBatchFromTo(value: number, index?: number): ListTasksRequest;

  getHasFile(): boolean;
  setHasFile(value: boolean): ListTasksRequest;
  hasHasFile(): boolean;
  clearHasFile(): ListTasksRequest;

  getSinceTime(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setSinceTime(value?: google_protobuf_timestamp_pb.Timestamp): ListTasksRequest;
  hasSinceTime(): boolean;
  clearSinceTime(): ListTasksRequest;

  getUntilTime(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setUntilTime(value?: google_protobuf_timestamp_pb.Timestamp): ListTasksRequest;
  hasUntilTime(): boolean;
  clearUntilTime(): ListTasksRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): ListTasksRequest.AsObject;
  static toObject(includeInstance: boolean, msg: ListTasksRequest): ListTasksRequest.AsObject;
  static serializeBinaryToWriter(message: ListTasksRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): ListTasksRequest;
  static deserializeBinaryFromReader(message: ListTasksRequest, reader: jspb.BinaryReader): ListTasksRequest;
}

export namespace ListTasksRequest {
  export type AsObject = {
    withTitleRegex?: string,
    withNumberFromToList: Array<number>,
    withSectorRegex?: string,
    withBatchFromToList: Array<number>,
    hasFile?: boolean,
    sinceTime?: google_protobuf_timestamp_pb.Timestamp.AsObject,
    untilTime?: google_protobuf_timestamp_pb.Timestamp.AsObject,
  }

  export enum WithTitleRegexCase { 
    _WITH_TITLE_REGEX_NOT_SET = 0,
    WITH_TITLE_REGEX = 1,
  }

  export enum WithSectorRegexCase { 
    _WITH_SECTOR_REGEX_NOT_SET = 0,
    WITH_SECTOR_REGEX = 3,
  }

  export enum HasFileCase { 
    _HAS_FILE_NOT_SET = 0,
    HAS_FILE = 6,
  }

  export enum SinceTimeCase { 
    _SINCE_TIME_NOT_SET = 0,
    SINCE_TIME = 7,
  }

  export enum UntilTimeCase { 
    _UNTIL_TIME_NOT_SET = 0,
    UNTIL_TIME = 8,
  }
}

export class ListTasksResponse extends jspb.Message {
  getTasksList(): Array<TaskData>;
  setTasksList(value: Array<TaskData>): ListTasksResponse;
  clearTasksList(): ListTasksResponse;
  addTasks(value?: TaskData, index?: number): TaskData;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): ListTasksResponse.AsObject;
  static toObject(includeInstance: boolean, msg: ListTasksResponse): ListTasksResponse.AsObject;
  static serializeBinaryToWriter(message: ListTasksResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): ListTasksResponse;
  static deserializeBinaryFromReader(message: ListTasksResponse, reader: jspb.BinaryReader): ListTasksResponse;
}

export namespace ListTasksResponse {
  export type AsObject = {
    tasksList: Array<TaskData.AsObject>,
  }
}

export class DeleteTaskRequest extends jspb.Message {
  getUuid(): string;
  setUuid(value: string): DeleteTaskRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): DeleteTaskRequest.AsObject;
  static toObject(includeInstance: boolean, msg: DeleteTaskRequest): DeleteTaskRequest.AsObject;
  static serializeBinaryToWriter(message: DeleteTaskRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): DeleteTaskRequest;
  static deserializeBinaryFromReader(message: DeleteTaskRequest, reader: jspb.BinaryReader): DeleteTaskRequest;
}

export namespace DeleteTaskRequest {
  export type AsObject = {
    uuid: string,
  }
}

export class DeleteTaskResponse extends jspb.Message {
  getTask(): TaskData | undefined;
  setTask(value?: TaskData): DeleteTaskResponse;
  hasTask(): boolean;
  clearTask(): DeleteTaskResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): DeleteTaskResponse.AsObject;
  static toObject(includeInstance: boolean, msg: DeleteTaskResponse): DeleteTaskResponse.AsObject;
  static serializeBinaryToWriter(message: DeleteTaskResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): DeleteTaskResponse;
  static deserializeBinaryFromReader(message: DeleteTaskResponse, reader: jspb.BinaryReader): DeleteTaskResponse;
}

export namespace DeleteTaskResponse {
  export type AsObject = {
    task?: TaskData.AsObject,
  }
}

