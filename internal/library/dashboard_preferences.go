package library

import "context"

// DashboardHiddenBookIDs reads the reader's display preference. Tag visibility
// and access to the books are checked separately.
func DashboardHiddenBookIDs(ctx context.Context, q Queryable, userID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT choice.key
		FROM user_settings u,
			json_each(CASE WHEN json_valid(u.settings) THEN u.settings ELSE '{}' END, '$.dashboardHiddenBooks') choice
		WHERE u.user_id = ? AND choice.type = 'true' AND typeof(choice.key) = 'text'
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
