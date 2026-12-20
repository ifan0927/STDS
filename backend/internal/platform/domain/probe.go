package domain

import "database/sql"

func Probe() bool { return sql.NullBool{}.Valid }
