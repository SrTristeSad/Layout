ALTER TABLE notifications DROP CONSTRAINT notifications_source_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_source_check CHECK(source IN ('chat','posts','social','moderation'));
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN ('message','comment','reaction','follow','friend_request','friend_accept','moderation_warning','moderation_report_resolved','moderation_appeal_accepted','moderation_appeal_rejected'));
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_kind_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_kind_check CHECK(kind IN ('message','comment','reaction','follow','friend_request','friend_accept','moderation_warning','moderation_report_resolved','moderation_appeal_accepted','moderation_appeal_rejected'));
ALTER TABLE notifications ADD CONSTRAINT moderation_system_actor CHECK(source<>'moderation' OR actor_id='00000000000000000000000000000000');
