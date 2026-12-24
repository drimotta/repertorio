ALTER TABLE songs ADD COLUMN attachments_json TEXT NOT NULL DEFAULT '[]';

UPDATE songs SET attachments_json = (
	SELECT json_group_array(json_object('id', l.id, 'category', l.category, 'name', l.name, 'url', l.url))
	FROM (
		SELECT
			id,
			CASE category
				WHEN 'recordings' THEN 'gravação'
				WHEN 'tabs' THEN 'tab/partitura'
				WHEN 'ideas' THEN 'ideias'
				ELSE category
			END AS category,
			name,
			url
		FROM song_links
		WHERE song_id = songs.id AND deleted_at IS NULL
		ORDER BY created_at, id
	) l
);

DROP TABLE song_links;
