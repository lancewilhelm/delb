ALTER TABLE `book_quotes` ADD `anchor` text DEFAULT '' NOT NULL;
--> statement-breakpoint
ALTER TABLE `book_quotes` ADD `color` text DEFAULT '' NOT NULL;
--> statement-breakpoint
ALTER TABLE `book_quotes` ADD `note` text DEFAULT '' NOT NULL;
--> statement-breakpoint
ALTER TABLE `book_quotes` ADD `progress` real;
--> statement-breakpoint
CREATE TABLE `book_bookmarks` (
	`id` text PRIMARY KEY NOT NULL,
	`user_id` text NOT NULL,
	`book_id` text NOT NULL,
	`location` text NOT NULL,
	`label` text DEFAULT '' NOT NULL,
	`progress` real NOT NULL,
	`created_at` integer NOT NULL,
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`book_id`) REFERENCES `books`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX `book_bookmarks_user_book_idx` ON `book_bookmarks` (`user_id`,`book_id`);
