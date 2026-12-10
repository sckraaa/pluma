package fixture

type conn struct{}

func (conn) QueryRow(...any) error       { return nil }
func (conn) QueryRows(...any) error      { return nil }
func (conn) QueryRowLeased(...any) error { return nil }

type dao struct{ CachedConn conn }

type svc struct{ Dao *dao }

func reads(d *dao, s *svc, other conn) {
	_ = d.CachedConn.QueryRow()     // plain
	_ = d.CachedConn.QueryRows()    // plain
	_ = s.Dao.CachedConn.QueryRow() // plain
	_ = d.CachedConn.QueryRowLeased()
	_ = other.QueryRow() // not a CachedConn
	// cacheaudit:ok the key is never deleted
	_ = d.CachedConn.QueryRow()
	_ = d.CachedConn.QueryRow() // cacheaudit:ok the key is never deleted
	// cacheaudit:ok
	_ = d.CachedConn.QueryRow() // plain: a marker without a reason
	_ = d.CachedConn.QueryRow() // cacheaudit:ok the key is never deleted
	_ = d.CachedConn.QueryRow() // plain: the marker above is about its own line
}
