CREATE INDEX `book_authors_author_idx` ON `book_authors` (`author_id`);
--> statement-breakpoint
CREATE INDEX `books_publisher_idx` ON `books` (`publisher_id`);
--> statement-breakpoint
CREATE INDEX `books_series_idx` ON `books` (`series_id`);
--> statement-breakpoint
CREATE INDEX `books_created_at_idx` ON `books` (`created_at`);
