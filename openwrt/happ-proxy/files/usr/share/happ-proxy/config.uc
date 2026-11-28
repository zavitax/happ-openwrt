#!/usr/bin/ucode
import { cursor } from 'uci';

const db = cursor();
const settings = db.get_all('happ', 'main') || {};
const subscriptions = [];
db.foreach('happ', 'subscription', (s) => {
	push(subscriptions, {
		id: s['.name'],
		name: s.name || s['.name'],
		url: s.url || '',
		enabled: s.enabled != '0',
		user_agent: s.user_agent || ''
	});
});
print({
	port: int(settings.port || '8089'),
	hpwnr: '/usr/bin/hpwnr',
	machine_id_file: '/etc/machine-id',
	cache_dir: '/var/cache/happ-proxy',
	ttl_seconds: int(settings.ttl_seconds || '3600'),
	timeout_seconds: int(settings.timeout_seconds || '60'),
	user_agent: settings.user_agent || 'Happ/4.8.3',
	subscriptions
});
