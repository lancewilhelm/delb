CREATE TABLE `kindle_gmail_connections` (
	`user_id` text PRIMARY KEY NOT NULL,
	`sender_address` text NOT NULL,
	`client_id` text NOT NULL,
	`encrypted_client_secret` text NOT NULL,
	`encrypted_refresh_token` text NOT NULL,
	`granted_scope` text NOT NULL,
	`created_at` integer NOT NULL,
	`updated_at` integer NOT NULL,
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade
);
