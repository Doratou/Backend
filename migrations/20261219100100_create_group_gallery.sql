-- +goose Up
CREATE TABLE gallery_albums (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups(id),
    created_by_member_id BIGINT NOT NULL,
    title VARCHAR(200) NOT NULL CHECK (length(btrim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    cover_media_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,
    UNIQUE(id, group_id),
    FOREIGN KEY(created_by_member_id, group_id) REFERENCES group_members(id, group_id)
);
CREATE TABLE gallery_media (
    id BIGSERIAL PRIMARY KEY,
    album_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    attachment_id BIGINT NOT NULL UNIQUE REFERENCES attachments(id),
    preview_attachment_id BIGINT UNIQUE REFERENCES attachments(id),
    created_by_member_id BIGINT NOT NULL,
    title VARCHAR(200) NOT NULL CHECK (length(btrim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    rotation INTEGER NOT NULL DEFAULT 0 CHECK (rotation IN (0,90,180,270)),
    duration_ms BIGINT CHECK (duration_ms > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,
    UNIQUE(id, album_id),
    FOREIGN KEY(album_id, group_id) REFERENCES gallery_albums(id, group_id),
    FOREIGN KEY(created_by_member_id, group_id) REFERENCES group_members(id, group_id),
    CHECK (preview_attachment_id IS NULL OR preview_attachment_id <> attachment_id)
);
ALTER TABLE gallery_albums ADD CONSTRAINT gallery_album_cover_fk
    FOREIGN KEY(cover_media_id, id) REFERENCES gallery_media(id, album_id)
    DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX gallery_albums_group_page ON gallery_albums(group_id,id DESC) WHERE deleted_at IS NULL;
CREATE INDEX gallery_media_album_page ON gallery_media(album_id,id DESC) WHERE deleted_at IS NULL;
CREATE TABLE gallery_file_deletions (
    object_key TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE gallery_file_deletions;
ALTER TABLE gallery_albums DROP CONSTRAINT gallery_album_cover_fk;
DROP TABLE gallery_media;
DROP TABLE gallery_albums;
