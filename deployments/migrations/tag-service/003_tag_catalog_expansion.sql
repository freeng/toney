INSERT INTO tag_service_tag_definition(code, name, category, data_type, cardinality, enabled, created_at, updated_at)
VALUES
('msg_count_7d', '近7天短信数', 'behavior', 'number', 'single', 1, NOW(), NOW()),
('msg_count_30d', '近30天短信数', 'behavior', 'number', 'single', 1, NOW(), NOW()),
('message_days_30d', '近30天触达天数', 'behavior', 'number', 'single', 1, NOW(), NOW()),
('night_message_ratio_high', '夜间短信占比高', 'time', 'bool', 'single', 1, NOW(), NOW()),
('biz_theme_travel', '出行主题', 'theme', 'string', 'multi', 1, NOW(), NOW()),
('biz_theme_education', '教育主题', 'theme', 'string', 'multi', 1, NOW(), NOW()),
('intent_refund', '退款意图', 'intent', 'bool', 'single', 1, NOW(), NOW()),
('intent_delivery', '履约意图', 'intent', 'bool', 'single', 1, NOW(), NOW()),
('intent_membership_renew', '会员续费意图', 'intent', 'bool', 'single', 1, NOW(), NOW()),
('risk_multi_platform_code', '多平台验证码风险', 'risk', 'bool', 'single', 1, NOW(), NOW()),
('risk_abnormal_night', '夜间异常触达风险', 'risk', 'bool', 'single', 1, NOW(), NOW()),
('risk_sensitive_keywords', '敏感关键词风险', 'risk', 'bool', 'single', 1, NOW(), NOW())
ON DUPLICATE KEY UPDATE
    name = VALUES(name),
    category = VALUES(category),
    data_type = VALUES(data_type),
    cardinality = VALUES(cardinality),
    enabled = VALUES(enabled),
    updated_at = VALUES(updated_at);
