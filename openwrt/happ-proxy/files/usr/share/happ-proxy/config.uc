#!/usr/bin/ucode
import { cursor } from 'uci';
import { connect } from 'ubus';

const db = cursor();
const settings = db.get_all('happ', 'main') || {};
const subscriptions = [];
const devices = [];
if (settings.listen_lan != '0') {
	let networks = settings.lan_interfaces || [];
	if (type(networks) == 'string') networks = [ networks ];
	if (!length(networks)) {
		db.foreach('firewall', 'zone', (zone) => {
			if (zone.name == 'lan') {
				let names = zone.network || [];
				if (type(names) == 'string') names = [ names ];
				for (let name in names) push(networks, name);
			}
		});
	}
	if (!length(networks)) networks = [ 'lan' ];
	const bus = connect();
	if (bus) {
		for (let name in networks) {
			const status = bus.call('network.interface.' + name, 'status');
			if (status && status.up && status.l3_device && index(devices, status.l3_device) < 0)
				push(devices, status.l3_device);
		}
		bus.disconnect();
	}
}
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
	listen_interfaces: devices,
	subscriptions
});
