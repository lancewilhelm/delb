CREATE TABLE `dismissed_similar_names` (
	`kind` text NOT NULL,
	`first_id` text NOT NULL,
	`second_id` text NOT NULL,
	`created_at` integer NOT NULL,
	PRIMARY KEY(`kind`, `first_id`, `second_id`)
);
