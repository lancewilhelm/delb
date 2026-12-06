CREATE TABLE `reader_connections` (
	`id` text PRIMARY KEY NOT NULL,
	`user_id` text NOT NULL,
	`name` text NOT NULL,
	`username` text NOT NULL,
	`secret_sha256` text NOT NULL,
	`kosync_key_sha256` text NOT NULL,
	`created_at` integer NOT NULL,
	`last_used_at` integer,
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE UNIQUE INDEX `reader_connections_username_unique` ON `reader_connections` (`username`);
--> statement-breakpoint
CREATE INDEX `reader_connections_user_id_idx` ON `reader_connections` (`user_id`);
