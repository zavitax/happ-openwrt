'use strict';
'require view';
'require form';
'require uci';
'require rpc';
'require ui';
'require poll';

var statusRPC = rpc.declare({ object: 'happ-proxy', method: 'status', expect: {} });
var controlRPC = rpc.declare({ object: 'happ-proxy', method: 'control', params: ['action'], expect: {} });
var refreshRPC = rpc.declare({ object: 'happ-proxy', method: 'refresh', params: ['id'], expect: {} });

function notice(error) {
	ui.addNotification(null, E('p', {}, String(error.message || error)), 'error');
}

function endpoint(id, format, address) {
	var port = uci.get('happ', 'main', 'port') || '8089';
	return 'http://' + (address || '127.0.0.1:' + port) + '/sub/' + encodeURIComponent(id) +
		(format && format !== 'raw' ? '?format=' + format : '');
}

function copyField(value) {
	// A selectable field also works on LuCI over HTTP, without Clipboard API support.
	return E('input', {
		'type': 'text', 'readonly': true, 'value': value,
		'style': 'width:100%;min-width:0;box-sizing:border-box;font-family:monospace',
		'click': function(ev) { ev.target.select(); }
	});
}

return view.extend({
	load: function() {
		return Promise.all([uci.load('happ'), L.resolveDefault(statusRPC(), { running: false })]);
	},

	render: function(data) {
		var statusBox = E('div', { 'class': 'cbi-section' });
		var refreshTable = E('div', { 'class': 'cbi-section' });
		var runningAction = false;
		var listenAddresses = data[1].listen_addresses || ['127.0.0.1:' + (uci.get('happ', 'main', 'port') || '8089')];

		function showURLs(id) {
			var addresses = ['127.0.0.1:' + (uci.get('happ', 'main', 'port') || '8089')].concat(listenAddresses);
			var groups = addresses.filter(function(address, index, values) {
				return address.indexOf('%') < 0 && values.indexOf(address) === index;
			}).map(function(address) {
				return E('div', { 'style': 'min-width:0;margin-bottom:1em' }, [
					E('h4', { 'style': 'overflow-wrap:anywhere' },
						(address.indexOf('127.') === 0 ? _('Localhost — ') : _('LAN — ')) + address)
				].concat(['singbox', 'raw', 'uri'].map(function(format) {
					return E('div', { 'style': 'min-width:0;margin-bottom:.5em' }, [
						E('small', {}, format === 'singbox' ? _('sing-box configuration') :
							format === 'raw' ? _('Raw provider configuration') : _('Share links')),
						copyField(endpoint(id, format, address))
					]);
				})));
			});
			// A separate dialog preserves any unsaved fields in LuCI's Edit modal.
			var dialog = E('dialog', {
				'class': 'happ-subscription-links',
				'aria-label': _('Subscription links'),
				'style': 'width:min(54rem,calc(100vw - 2rem));max-height:85vh;overflow:auto;box-sizing:border-box;padding:1.25rem;border:1px solid #888;border-radius:.5rem;font:inherit'
			}, [
				E('h3', {}, _('Subscription links')),
				E('p', {}, _('Select a field to copy its URL. Localhost URLs are for router-side clients; LAN URLs are for other LAN devices.')),
				E('div', { 'style': 'max-height:65vh;overflow:auto;min-width:0' }, groups),
				E('div', { 'class': 'right' }, E('button', {
					'type': 'button', 'class': 'cbi-button', 'click': function() { dialog.close(); }
				}, _('Close')))
			]);
			dialog.addEventListener('close', function() { dialog.remove(); });
			dialog.addEventListener('keydown', function(ev) { ev.stopPropagation(); });
			document.body.appendChild(dialog);
			dialog.showModal();
		}

		function renderStatus(s) {
			if (Array.isArray(s.listen_addresses)) listenAddresses = s.listen_addresses;
			statusBox.replaceChildren(
				E('h3', {}, _('Subscription proxy')),
				E('p', {}, s.running ? _('Running') : _('Stopped')),
				E('p', {}, _('Start at boot: ') + (s.boot_enabled ? _('enabled') : _('disabled'))),
				E('p', {}, _('HWID from /etc/machine-id: ') + (s.hwid || _('unavailable'))),
				E('p', {}, s.helper_installed ? _('hpwnr installed') : _('hpwnr is missing')),
				E('p', { 'style': 'overflow-wrap:anywhere' }, _('Listening addresses: ') + listenAddresses.join(', '))
			);
			var buttons = E('div', { 'class': 'cbi-page-actions' });
			['start', 'stop', 'restart', s.boot_enabled ? 'disable' : 'enable'].forEach(function(action) {
				buttons.appendChild(E('button', {
					'class': 'cbi-button cbi-button-action',
					'style': 'margin-right:.5em',
					'disabled': runningAction,
					'click': ui.createHandlerFn(this, function() {
						runningAction = true;
						return controlRPC(action).then(function(result) {
							if (result.error) throw new Error(result.error);
							return statusRPC();
						}).then(renderStatus).catch(notice).finally(function() {
							runningAction = false;
						});
					})
				}, action === 'enable' ? _('Enable at boot') :
					action === 'disable' ? _('Disable at boot') :
					action === 'start' ? _('Start') : action === 'stop' ? _('Stop') : _('Restart')));
			});
			statusBox.appendChild(buttons);

			refreshTable.replaceChildren(E('h3', {}, _('Subscription status')));
			var rows = (s.subscriptions || []).map(function(sub) {
				return E('tr', { 'class': 'tr' }, [
					E('td', { 'class': 'td' }, sub.name || sub.id),
					E('td', { 'class': 'td' }, sub.refreshing ? _('Refreshing…') :
						sub.cached ? String(sub.nodes) + ' / ' + sub.format : _('Not fetched')),
					E('td', { 'class': 'td' }, sub.cached ? new Date(sub.fetched_at).toLocaleString() : '—'),
					E('td', { 'class': 'td', 'style': 'max-width:25em;overflow-wrap:anywhere' }, sub.last_error || ''),
					E('td', { 'class': 'td' }, E('button', {
						'class': 'cbi-button cbi-button-action',
						'disabled': !!sub.refreshing,
						'click': ui.createHandlerFn(this, function() {
							return refreshRPC(sub.id).then(function(result) {
								if (result.error) throw new Error(result.error);
								return statusRPC();
							}).then(renderStatus).catch(notice);
						})
					}, _('Refresh')))
				]);
			});
			if (!rows.length) {
				refreshTable.appendChild(E('p', {}, _('Enable a subscription, save and apply to start fetching.')));
			} else {
				refreshTable.appendChild(E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr table-titles' }, [
						E('th', { 'class': 'th' }, _('Subscription')),
						E('th', { 'class': 'th' }, _('Node occurrences / format')),
						E('th', { 'class': 'th' }, _('Last success')),
						E('th', { 'class': 'th' }, _('Last error')),
						E('th', { 'class': 'th' }, _('Actions'))
					])
				].concat(rows)));
			}
		}

		var m = new form.Map('happ', _('HAPP subscriptions'),
			_('Source URLs are stored in /etc/config/happ. Use Edit to enter an encrypted HAPP link or an HTTPS subscription URL. Subscription links opens the localhost and LAN addresses. Raw preserves the provider configuration; converted formats may omit unsupported options.'));
		var s = m.section(form.NamedSection, 'main', 'settings', _('Service settings'));
		var o = s.option(form.Value, 'port', _('Local HTTP port'));
		o.datatype = 'range(1024,65535)';
		o.default = '8089';
		o.rmempty = false;
		o = s.option(form.Flag, 'listen_lan', _('Listen on LAN addresses'));
		o.default = '1';
		o.rmempty = false;
		o = s.option(form.DynamicList, 'lan_interfaces', _('LAN interfaces'));
		o.description = _('Optional logical network interfaces. Leave empty to use every network in the LAN firewall zone.');
		o.datatype = 'uciname';
		o.placeholder = 'lan';
		o.depends('listen_lan', '1');
		o = s.option(form.Value, 'user_agent', _('User-Agent'));
		o.default = 'Happ/4.8.3';
		o.rmempty = false;
		o = s.option(form.Value, 'ttl_seconds', _('Refresh interval (seconds)'));
		o.datatype = 'range(60,604800)';
		o.default = '3600';
		o.rmempty = false;
		o = s.option(form.Value, 'timeout_seconds', _('Fetch timeout (seconds)'));
		o.datatype = 'range(5,300)';
		o.default = '60';
		o.rmempty = false;

		s = m.section(form.GridSection, 'subscription', _('Subscriptions'));
		s.anonymous = true;
		s.addremove = true;
		s.sortable = true;
		s.nodescriptions = true;
		o = s.option(form.Flag, 'enabled', _('Enabled'));
		o.default = '1';
		o.rmempty = false;
		o = s.option(form.Value, 'name', _('Name'));
		o.rmempty = false;
		o = s.option(form.Value, 'url', _('Source subscription URL'));
		o.description = _('Encrypted happ://crypt… link or ordinary https:// subscription URL.');
		o.password = true;
		o.modalonly = true;
		o.rmempty = false;
		o.validate = function(section, value) {
			value = (value || '').trim();
			if (/^happ:\/\/crypt(?:[2-5])?\/\S+$/.test(value)) return true;
			try {
				var parsed = new URL(value);
				if (/^https:\/\//i.test(value) && parsed.protocol === 'https:' && parsed.hostname && !/\s/.test(value) && parsed.port !== '0') return true;
			} catch (e) {}
			return _('Enter an encrypted happ://crypt… link or a valid https:// subscription URL.');
		};
		o = s.option(form.Value, 'user_agent', _('User-Agent override'));
		o.modalonly = true;
		o.placeholder = _('Use service default');
		o = s.option(form.DummyValue, '_local_urls', _('Subscription links'));
		o.rawhtml = true;
		o.renderWidget = function(section) {
			var address = listenAddresses.filter(function(value) {
				return value.indexOf('127.') !== 0 && value.indexOf('[::1]') !== 0 && value.indexOf('%') < 0;
			})[0] || listenAddresses[0];
			var preview = endpoint(section, 'raw', address);
			return E('div', { 'style': 'min-width:0;max-width:22rem' }, [
				E('span', {
					'style': 'display:block;width:20rem;max-width:30vw;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;font-family:monospace;margin-bottom:.4em',
					'title': preview
				}, preview),
				E('button', {
					'type': 'button', 'class': 'cbi-button cbi-button-action',
					'click': function() { showURLs(section); }
				}, _('Subscription links'))
			]);
		};

		return m.render().then(function(formNode) {
			renderStatus(data[1]);
			poll.add(function() {
				return statusRPC().then(renderStatus).catch(function() {});
			}, 5);
			return E('div', {}, [statusBox, refreshTable, formNode]);
		});
	}
});
