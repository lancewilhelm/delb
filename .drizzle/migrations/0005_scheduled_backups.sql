CREATE TABLE `backup_settings` (
	`id` integer PRIMARY KEY NOT NULL,
	`enabled` integer DEFAULT false NOT NULL,
	`frequency` text DEFAULT 'daily' NOT NULL,
	`time_of_day` text DEFAULT '03:00' NOT NULL,
	`weekday` integer DEFAULT 0 NOT NULL,
	`interval_hours` integer DEFAULT 24 NOT NULL,
	`time_zone` text DEFAULT 'UTC' NOT NULL,
	`directory` text DEFAULT '' NOT NULL,
	`keep` integer DEFAULT 7 NOT NULL,
	`updated_by` text,
	`updated_at` integer NOT NULL,
	FOREIGN KEY (`updated_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null,
	CONSTRAINT `backup_settings_singleton` CHECK(`id` = 1)
);
--> statement-breakpoint
CREATE TABLE `backup_runs` (
	`id` integer PRIMARY KEY AUTOINCREMENT NOT NULL,
	`trigger` text NOT NULL,
	`status` text NOT NULL,
	`started_at` integer NOT NULL,
	`finished_at` integer NOT NULL,
	`file_name` text,
	`size_bytes` integer,
	`error` text,
	`requested_by` text,
	FOREIGN KEY (`requested_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `backup_runs_started_idx` ON `backup_runs` (`started_at`);
