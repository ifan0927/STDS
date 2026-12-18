package application

// DescribeUser exposes describeUser to the tests: only administrators may
// view people today, so no use case shows how the allowed actions follow
// an actor who may view but not change them.
var DescribeUser = describeUser
