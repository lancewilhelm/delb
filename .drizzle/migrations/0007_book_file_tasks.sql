CREATE TABLE `book_file_tasks` (
	`id` text PRIMARY KEY NOT NULL,
	`book_id` text NOT NULL,
	`kind` text NOT NULL,
	`source_file_id` text,
	`target_format` text,
	`replace_existing` integer DEFAULT 0 NOT NULL,
	`status` text NOT NULL,
	`error` text,
	`requested_by` text,
	`created_at` integer NOT NULL,
	`started_at` integer,
	`finished_at` integer,
	`updated_at` integer NOT NULL,
	FOREIGN KEY (`book_id`) REFERENCES `books`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`source_file_id`) REFERENCES `book_files`(`id`) ON UPDATE no action ON DELETE set null,
	FOREIGN KEY (`requested_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `book_file_tasks_book_kind_idx` ON `book_file_tasks` (`book_id`,`kind`,`created_at`);
--> statement-breakpoint
CREATE INDEX `book_file_tasks_status_idx` ON `book_file_tasks` (`status`,`created_at`);
