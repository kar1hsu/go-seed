-- +goose Up
-- Retire only the two seeded actions. No replacement grants or changes to settings.
UPDATE policy_states p JOIN menu_states s ON s.id = p.id
SET p.version = p.version + 1, s.revision = s.revision + 1
WHERE p.id = 1;

DELETE rm FROM role_menus rm JOIN menus m ON m.id = rm.menu_id
WHERE m.built_in AND m.kind = 'button'
  AND m.permission IN ('system.setting.member_rate', 'system.setting.audit_retention');

-- menu_dependencies owned by these buttons are removed by their foreign key.
DELETE FROM menus
WHERE built_in AND kind = 'button'
  AND permission IN ('system.setting.member_rate', 'system.setting.audit_retention');
