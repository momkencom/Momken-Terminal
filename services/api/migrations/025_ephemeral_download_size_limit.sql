ALTER TABLE ephemeral_download_links
  DROP CONSTRAINT IF EXISTS ephemeral_download_links_file_size_check;

ALTER TABLE ephemeral_download_links
  ADD CONSTRAINT ephemeral_download_links_file_size_check
  CHECK (file_size >= 0 AND file_size <= 209715200);
