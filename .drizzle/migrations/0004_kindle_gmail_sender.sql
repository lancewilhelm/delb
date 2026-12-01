DROP TABLE `kindle_gmail_connections`;
--> statement-breakpoint
CREATE TABLE `kindle_gmail_sender` (
	`id` integer PRIMARY KEY NOT NULL,
	`sender_address` text NOT NULL,
	`client_id` text NOT NULL,
	`encrypted_client_secret` text NOT NULL,
	`encrypted_refresh_token` text NOT NULL,
	`granted_scope` text NOT NULL,
	`connected_by` text,
	`created_at` integer NOT NULL,
	`updated_at` integer NOT NULL,
	FOREIGN KEY (`connected_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null,
	CONSTRAINT `kindle_gmail_sender_singleton` CHECK(`id` = 1)
);
