package postgres

// LikePattern exposes likePattern to the tests, which run without a
// database.
var LikePattern = likePattern

// RowOffset exposes rowOffset to the tests, so its overflow is tested
// without a database too.
var RowOffset = rowOffset
