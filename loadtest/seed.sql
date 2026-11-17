INSERT INTO users (id, nickname, photo_url)
VALUES (42, 'loadtest-user', 'https://example.com/loadtest-user.png')
ON CONFLICT (id) DO NOTHING;
