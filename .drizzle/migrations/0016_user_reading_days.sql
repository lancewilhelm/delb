CREATE TABLE `user_reading_days` (
	`user_id` text NOT NULL,
	`book_id` text NOT NULL,
	`day` text NOT NULL,
	`from_progress` real,
	`to_progress` real,
	PRIMARY KEY(`user_id`, `book_id`, `day`),
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`book_id`) REFERENCES `books`(`id`) ON UPDATE no action ON DELETE cascade
);
