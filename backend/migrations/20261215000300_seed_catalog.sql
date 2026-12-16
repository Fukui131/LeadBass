-- +goose Up
INSERT INTO leadbass.lessons (id) VALUES (1),(2),(3),(4),(8),(9),(10),(5),(6),(7);
INSERT INTO leadbass.practice_menus (id) VALUES
    ('first'), ('walk'), ('strings'), ('groove'), ('scale-round-trip'), ('scale-thirds');

-- +goose Down
DELETE FROM leadbass.practice_menus
WHERE id IN ('first','walk','strings','groove','scale-round-trip','scale-thirds');
DELETE FROM leadbass.lessons WHERE id IN (1,2,3,4,5,6,7,8,9,10);
