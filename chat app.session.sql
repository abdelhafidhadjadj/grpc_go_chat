


--@block
SELECT * FROM users

--@block
DELETE FROM rooms WHERE id='90f35364-fe45-48e8-b5c6-f4d46aeda23b';
--@block
SELECT * FROM rooms
--@block
SELECT * FROM room_members
--@block
SELECT * FROM messages


--@block
DELETE FROM users;

--@block
DROP TABLE IF EXISTS messages CASCADE;


