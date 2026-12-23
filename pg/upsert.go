package pg

import "github.com/denisaditya0/squill"

// WasInserted reports whether the current row was INSERTed rather than UPDATEed
// by an upsert: (xmax = 0). Use it in RETURNING to split the two cases in one
// round trip:
//
//	db.InsertInto(t).Columns("host").Values(h).
//	    OnConflict("host").DoUpdate("host").
//	    Returning("host", squill.As(pg.WasInserted(), "is_insert"))
//
// xmax is PostgreSQL's deleting-transaction id; an inserted row has none, an
// updated row has the transaction that replaced the old version.
func WasInserted() squill.Value[bool] {
	return squill.NewValue[bool](own("pg.WasInserted", squill.Op(squill.Raw("xmax"), "=", squill.Raw("0"))))
}
