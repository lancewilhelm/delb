CREATE TABLE `wishlist_items` (
	`id` text PRIMARY KEY NOT NULL,
	`user_id` text NOT NULL,
	`position` integer NOT NULL,
	`form` text NOT NULL,
	`this_edition` integer DEFAULT false NOT NULL,
	`title` text NOT NULL,
	`authors` text NOT NULL,
	`isbn` text,
	`note` text DEFAULT '' NOT NULL,
	`provider` text,
	`item` text,
	`book_id` text,
	`created_at` integer NOT NULL,
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`book_id`) REFERENCES `books`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `wishlist_items_user_position_idx` ON `wishlist_items` (`user_id`,`position`);
--> statement-breakpoint
CREATE INDEX `wishlist_items_book_idx` ON `wishlist_items` (`book_id`);
