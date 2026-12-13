package internal

// FlashCookieName is the cookie used to carry flash messages across requests.
// Exposed on internal so both the flash implementation and the thxtest
// helpers refer to a single definition.
const FlashCookieName = "__thx_flash"
