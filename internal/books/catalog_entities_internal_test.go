package books

import "testing"

// The visibility fragment decides which authors, publishers, series, tags,
// and genres a reader can find. Each one must join visible_books.
func TestVisibleEntitySQLJoinsVisibleBooks(t *testing.T) {
	for kind, want := range map[entityKind]string{
		entityAuthors:    `EXISTS (SELECT 1 FROM book_authors ba INNER JOIN books b ON b.id = ba.book_id INNER JOIN visible_books vb ON vb.book_id = b.id WHERE ba.author_id = authors.id AND vb.user_id = ?)`,
		entityTags:       `EXISTS (SELECT 1 FROM book_tags bt INNER JOIN books b ON b.id = bt.book_id INNER JOIN visible_books vb ON vb.book_id = b.id WHERE bt.tag_id = tags.id AND vb.user_id = ?)`,
		entityGenres:     `EXISTS (SELECT 1 FROM book_genres bg INNER JOIN books b ON b.id = bg.book_id INNER JOIN visible_books vb ON vb.book_id = b.id WHERE bg.genre_id = genres.id AND vb.user_id = ?)`,
		entityPublishers: `EXISTS (SELECT 1 FROM books b INNER JOIN visible_books vb ON vb.book_id = b.id WHERE b.publisher_id = publishers.id AND vb.user_id = ?)`,
		entitySeries:     `EXISTS (SELECT 1 FROM books b INNER JOIN visible_books vb ON vb.book_id = b.id WHERE b.series_id = series.id AND vb.user_id = ?)`,
	} {
		if got := visibleEntitySQL(kind); got != want {
			t.Errorf("visibleEntitySQL(%q)\n got %s\nwant %s", kind, got, want)
		}
	}
}
