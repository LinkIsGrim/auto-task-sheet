import * as jspb from 'google-protobuf'

import * as google_protobuf_timestamp_pb from 'google-protobuf/google/protobuf/timestamp_pb'; // proto import: "google/protobuf/timestamp.proto"


export class GetTimeRequest extends jspb.Message {
  getClientRequestTime(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setClientRequestTime(value?: google_protobuf_timestamp_pb.Timestamp): GetTimeRequest;
  hasClientRequestTime(): boolean;
  clearClientRequestTime(): GetTimeRequest;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): GetTimeRequest.AsObject;
  static toObject(includeInstance: boolean, msg: GetTimeRequest): GetTimeRequest.AsObject;
  static serializeBinaryToWriter(message: GetTimeRequest, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): GetTimeRequest;
  static deserializeBinaryFromReader(message: GetTimeRequest, reader: jspb.BinaryReader): GetTimeRequest;
}

export namespace GetTimeRequest {
  export type AsObject = {
    clientRequestTime?: google_protobuf_timestamp_pb.Timestamp.AsObject,
  }
}

export class GetTimeResponse extends jspb.Message {
  getClientSetTime(): google_protobuf_timestamp_pb.Timestamp | undefined;
  setClientSetTime(value?: google_protobuf_timestamp_pb.Timestamp): GetTimeResponse;
  hasClientSetTime(): boolean;
  clearClientSetTime(): GetTimeResponse;

  serializeBinary(): Uint8Array;
  toObject(includeInstance?: boolean): GetTimeResponse.AsObject;
  static toObject(includeInstance: boolean, msg: GetTimeResponse): GetTimeResponse.AsObject;
  static serializeBinaryToWriter(message: GetTimeResponse, writer: jspb.BinaryWriter): void;
  static deserializeBinary(bytes: Uint8Array): GetTimeResponse;
  static deserializeBinaryFromReader(message: GetTimeResponse, reader: jspb.BinaryReader): GetTimeResponse;
}

export namespace GetTimeResponse {
  export type AsObject = {
    clientSetTime?: google_protobuf_timestamp_pb.Timestamp.AsObject,
  }
}

