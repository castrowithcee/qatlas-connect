---
description: >
  Describes the Telegram tools that approve and decline suggested posts.
type: knowledge
edit: shared
created: 2026-10-22
updated: 2026-10-22
---

# Suggested posts

`telegram.suggested-posts.approve` (`create`) and `telegram.suggested-posts.decline` (`update`, `tools` list only,
final) decide a suggested post in the direct messages chat of a channel. That chat must be bound by numeric ID; an
`@username` is refused locally. Approving and declining send no price; a send tool can propose one with
`suggested_post_parameters`, see [send options](README.md#send-options).
