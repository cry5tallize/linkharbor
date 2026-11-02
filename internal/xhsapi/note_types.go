package xhsapi

import "github.com/cry5tallize/xhs_spider_desktop/internal/content"

// Compatibility names for the normalized content model. Protocol decoding
// keeps its public contract while consumers depend on content directly.
type Note = content.Note
type NoteUser = content.NoteUser
type NoteTag = content.NoteTag
type NoteInteractions = content.NoteInteractions
type NoteVideoInfo = content.NoteVideoInfo
type VideoMetadata = content.VideoMetadata
type VideoImageInfo = content.VideoImageInfo
type VideoMediaSource = content.VideoMediaSource
type StreamMetadata = content.StreamMetadata
type VideoStream = content.VideoStream
type VideoStreamSource = content.VideoStreamSource
type NoteImageInfo = content.NoteImageInfo
type ImageVariant = content.ImageVariant
type ImageVariantSource = content.ImageVariantSource
