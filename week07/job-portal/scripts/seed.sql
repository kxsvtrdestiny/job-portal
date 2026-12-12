INSERT INTO users(email,password_hash,role) VALUES('demo@example.invalid','disabled','hr') ON CONFLICT DO NOTHING;
INSERT INTO jobs(hr_id,title,company,location,description,requirements,open)
SELECT id,'前端开发实习生','云屿科技','杭州','参与校园产品的界面设计与开发，协作优化交互体验。','熟悉 Vue、JavaScript 和 CSS，有团队项目经验。',true FROM users WHERE email='demo@example.invalid' AND role='hr' AND NOT EXISTS (SELECT FROM jobs WHERE hr_id=users.id);
