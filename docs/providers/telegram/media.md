---
description: >
  Describes the Telegram tools that send photos, documents, videos, audio, voice messages, albums, rich messages, and live photos.
type: knowledge
edit: shared
created: 2026-10-22
updated: 2026-10-22
---

# Media

`telegram.photos.send`, `telegram.documents.send`, `telegram.videos.send`, `telegram.animations.send`,
`telegram.video-notes.send`, `telegram.audio.send`, `telegram.voice.send`, and `telegram.media-groups.send` (`create`)
send one file of that kind or an album. Photos and videos may be mixed in an album, with an optional `type` per
item; documents and audio files form albums of their own, and a voice message is never part of one. Each file
comes from exactly one of `local_path` or `file_ref`, an album takes the choice per item, and a URL is never a
source. The options of [`telegram.messages.send`](messages.md) and the [send options](README.md#send-options) that
apply carry over; an album shows its caption on
its first item, and a video note takes neither caption nor `parse_mode`. A `file_ref` must come from the selected
chat itself; any other one, as under [Files](files.md), is refused before the credential is read, even from another
bound chat. Its size is not known locally; Telegram enforces the limits.

A single-medium send also takes, in the same call, what Telegram accepts for its kind. A value the kind or the
source does not allow is refused before the credential is read.

| Argument | Tools |
| --- | --- |
| `has_spoiler`, `show_caption_above_media` | photos, videos, animations, live-photos |
| `duration` | animations, audio, video-notes, videos, voice |
| `width`, `height` | animations, videos |
| `length` | video-notes |
| `performer`, `title` (at most 256 characters) | audio |
| `disable_content_type_detection` | documents, only with `local_path` |
| `thumbnail_local_path` | animations, audio, documents, video-notes, videos, only with `local_path` |
| `cover_local_path` or `cover_file_ref`, `start_timestamp`, `supports_streaming` | videos |

A thumbnail is a new JPEG under 200 kB, at most 320 pixels wide and high; Telegram would ignore any other, and it
cannot reuse one. A cover is a local image up to 10 MB or a `file_ref` of a photo of the selected chat. Both
follow the file rules above and count against the upload limits.

In `telegram.media-groups.send` these are members of an item, by its type: `has_spoiler` and
`show_caption_above_media` for photos and videos; `duration` for videos and audio; `width`, `height`,
`start_timestamp`, `supports_streaming`, and the cover for videos; `performer` and `title` for audio; the
thumbnail for videos, documents, and audio with `local_path`. `disable_content_type_detection` is not offered
there, since Telegram always sets it for a document of an album.

## Rich messages

`telegram.rich-messages.send` (`create`) sends one rich message of the modeled block types, which its schema lists.
Files come only from `local_path` or a `file_ref` of the selected chat, never a URL; buttons follow the
[inline keyboard rules](messages.md#inline-keyboard), with no web-app or login targets, and drafts are not offered.
The [send options](README.md#send-options) apply.
A repeated send can post twice.

## Live photos

`telegram.live-photos.send` (`create`) sends a live photo: a video of at most 10 seconds and 10 MB from
`local_path` or `file_ref`, and its still image of up to 10 MB from `photo_local_path` or `photo_file_ref`. Both
are required and follow the rules above; the options are those of the other media tools, and a live photo is
never part of an album. Its result `file_ref` is that of the video.
