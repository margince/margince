-- 1795676483: a_website_form_can_tell_the_owner_about_each_post.
SET LOCAL lock_timeout = '3s';

-- When set, each accepted post raises a notice for the owner of the lead it
-- lands on. Off by default, so no existing form starts notifying.
ALTER TABLE web_form ADD COLUMN IF NOT EXISTS notify_owner boolean NOT NULL DEFAULT false;
