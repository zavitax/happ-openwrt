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

function endpoint(id, format) {
	var port = uci.get('happ', 'main', 'port') || '8089';
	return 'http://127.0.0.1:' + port + '/sub/' + encodeURIComponent(id) +
		(format && format !== 'raw' ? '?format=' + format : '');
}

function copyField(value) {
	// A selectable field also works on LuCI over HTTP, without Clipboard API support.
	return E('input', {
		'type': 'text', 'readonly': true, 'value': value,
		'style': 'width:100%;font-family:monospace',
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

		function renderStatus(s) {
			statusBox.replaceChildren(
				E('h3', {}, _('Subscription proxy')),
				E('p', {}, s.running ? _('Running') : _('Stopped')),
				E('p', {}, _('Start at boot: ') + (s.boot_enabled ? _('enabled') : _('disabled'))),
				E('p', {}, _('HWID from /etc/machine-id: ') + (s.hwid || _('unavailable'))),
				E('p', {}, s.helper_installed ? _('hpwnr installed') : _('hpwnr is missing'))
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
					E('td', { 'class': 'td' }, sub.last_error || ''),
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
			_('Encrypted links are stored in /etc/config/happ. Localhost URLs are for clients running on the router. Raw preserves the provider configuration; converted formats may omit unsupported options.'));
		var s = m.section(form.NamedSection, 'main', 'settings', _('Service settings'));
		var o = s.option(form.Value, 'port', _('Local HTTP port'));
		o.datatype = 'range(1024,65535)';
		o.default = '8089';
		o.rmempty = false;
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

		s = m.section(form.GridSection, 'subscription', _('Encrypted subscriptions'));
		s.anonymous = true;
		s.addremove = true;
		s.sortable = true;
		s.nodescriptions = true;
		o = s.option(form.Flag, 'enabled', _('Enabled'));
		o.default = '1';
		o.rmempty = false;
		o = s.option(form.Value, 'name', _('Name'));
		o.rmempty = false;
		o = s.option(form.Value, 'url', _('Encrypted HAPP URL'));
		o.password = true;
		o.rmempty = false;
		o.validate = function(section, value) {
			return /^happ:\/\/crypt(?:[2-5])?\/\S+$/.test((value || '').trim()) ||
				_('Enter a happ://crypt/, crypt2/, crypt3/, crypt4/ or crypt5/ URL.');
		};
		o = s.option(form.Value, 'user_agent', _('User-Agent override'));
		o.modalonly = true;
		o.placeholder = _('Use service default');
		o = s.option(form.DummyValue, '_local_urls', _('Local subscription URLs'));
		o.rawhtml = true;
		o.renderWidget = function(section) {
			return E('div', {}, ['raw', 'uri', 'singbox'].map(function(format) {
				return E('div', { 'style': 'margin-bottom:.4em' }, [
					E('small', {}, format), copyField(endpoint(section, format))
				]);
			}));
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
