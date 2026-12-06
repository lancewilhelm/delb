CREATE TABLE `kosync_progress` (
	`user_id` text NOT NULL,
	`document` text NOT NULL,
	`book_id` text,
	`progress` text NOT NULL,
	`percentage` real NOT NULL,
	`device` text DEFAULT '' NOT NULL,
	`device_id` text DEFAULT '' NOT NULL,
	`updated_at` integer NOT NULL,
	PRIMARY KEY (`user_id`, `document`),
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`book_id`) REFERENCES `books`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `kosync_progress_user_book_idx` ON `kosync_progress` (`user_id`, `book_id`);
--> statement-breakpoint
CREATE TABLE `book_file_koreader_hashes` (
	`file_id` text PRIMARY KEY NOT NULL,
	`partial_md5` text NOT NULL,
	`file_size` integer NOT NULL,
	`file_mtime_ns` integer NOT NULL,
	FOREIGN KEY (`file_id`) REFERENCES `book_files`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX `book_file_koreader_hashes_partial_md5_idx` ON `book_file_koreader_hashes` (`partial_md5`);
