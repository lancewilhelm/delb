package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
)

// These controls separate the effect of the SQL from the effect of the
// language. `uncorrelated` gives Delb's handler the query that the Blood port
// has to use, and `ungrouped` also drops the GROUP BY, which has no effect on
// the result because each join matches at most one row per book.
const (
	joinVisible  = " INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ? "
	whereVisible = ` WHERE ((SELECT role FROM users WHERE id = ?1) IN ('owner', 'admin') OR (b.id NOT IN (SELECT bt.book_id FROM book_tags bt INNER JOIN user_tag_rules r ON r.tag_id = bt.tag_id WHERE r.user_id = ?1 AND r.mode = 'block') AND (NOT EXISTS (SELECT 1 FROM user_tag_rules r WHERE r.user_id = ?1 AND r.mode = 'allow') OR b.id IN (SELECT bt.book_id FROM book_tags bt INNER JOIN user_tag_rules r ON r.tag_id = bt.tag_id WHERE r.user_id = ?1 AND r.mode = 'allow')))) `
)

type rewriteDriver struct {
	inner               driver.Driver
	ungrouped, keepView bool
}

type rewriteConn struct {
	driver.Conn
	ungrouped, keepView bool
}

func (d rewriteDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.inner.Open(name)
	return rewriteConn{Conn: conn, ungrouped: d.ungrouped, keepView: d.keepView}, err
}

func (c rewriteConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, joinVisible) {
		if !c.keepView {
			query = strings.Replace(query, joinVisible, whereVisible, 1)
			// Requests with a cursor have a condition of their own.
			query = strings.Replace(query, whereVisible+" WHERE ", whereVisible+" AND ", 1)
		}
		if c.ungrouped {
			query = strings.Replace(query, "GROUP BY b.id", "", 1)
		}
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

// openRewritten opens the pool with the same settings as internal/db.
func openRewritten(path string, inner driver.Driver, ungrouped, keepView bool) (*sql.DB, error) {
	sql.Register("rewrite", rewriteDriver{inner: inner, ungrouped: ungrouped, keepView: keepView})
	pool, err := sql.Open("rewrite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(4)
	pool.SetMaxIdleConns(4)
	return pool, nil
}
