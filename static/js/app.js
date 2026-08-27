(function() {
    'use strict';

    var API_BASE = '/api/v1';
    var currentMaskType = 'phone';
    var uploadedFile = null;
    var currentJobId = null;
    var logCurrentPage = 1;
    var logCurrentPageSize = 20;
    var logAutoRefreshTimer = null;
    var keyAutoRefreshTimer = null;
    var logAutoRefreshEnabled = true;

    function $(id) {
        return document.getElementById(id);
    }

    function init() {
        initTabs();
        initTheme();
        initStatusCheck();
        initMaskRules();
        initCryptoPage();
        initBatchPage();
        initKeyPage();
        initLogPage();
        initHealthPage();
        loadKeys();
        loadLogs();
        setupAutoRefresh();
    }

    function initTabs() {
        var tabs = document.querySelectorAll('.tab-btn');
        tabs.forEach(function(tab) {
            tab.addEventListener('click', function() {
                var target = tab.getAttribute('data-tab');
                tabs.forEach(function(t) { t.classList.remove('active'); });
                tab.classList.add('active');
                document.querySelectorAll('.tab-content').forEach(function(c) {
                    c.classList.remove('active');
                });
                var content = document.getElementById('tab-' + target);
                if (content) content.classList.add('active');

                if (target === 'keys') loadKeys();
                if (target === 'logs') loadLogs();
                if (target === 'health') checkHealth();
            });
        });
    }

    function initTheme() {
        var saved = localStorage.getItem('privacy-mask-theme');
        if (saved === 'dark') {
            document.documentElement.setAttribute('data-theme', 'dark');
            $('themeIcon').textContent = '☀️';
        }

        $('themeToggle').addEventListener('click', function() {
            var current = document.documentElement.getAttribute('data-theme') || 'light';
            if (current === 'dark') {
                document.documentElement.removeAttribute('data-theme');
                $('themeIcon').textContent = '🌙';
                localStorage.setItem('privacy-mask-theme', 'light');
            } else {
                document.documentElement.setAttribute('data-theme', 'dark');
                $('themeIcon').textContent = '☀️';
                localStorage.setItem('privacy-mask-theme', 'dark');
            }
        });
    }

    function initStatusCheck() {
        fetch(API_BASE + '/health')
            .then(function(r) { return r.json(); })
            .then(function(data) {
                if (data.code === 0) {
                    setStatus('ok', '服务在线');
                } else {
                    setStatus('error', '服务异常');
                }
            })
            .catch(function() {
                setStatus('error', '无法连接');
            });
    }

    function setStatus(level, text) {
        var el = $('serverStatus');
        el.className = 'status-indicator status-' + level;
        el.querySelector('.status-text').textContent = text;
    }

    function showToast(message, type) {
        type = type || 'info';
        var container = $('toastContainer');
        var toast = document.createElement('div');
        toast.className = 'toast toast-' + type;
        toast.textContent = message;
        container.appendChild(toast);
        setTimeout(function() {
            toast.style.animation = 'slideIn 0.3s ease reverse forwards';
            setTimeout(function() { toast.remove(); }, 300);
        }, 3000);
    }

    function showModal(title, bodyHtml, onConfirm) {
        $('modalTitle').textContent = title;
        $('modalBody').innerHTML = bodyHtml;
        var footer = $('modalFooter');
        footer.innerHTML = '';

        var closeBtn = document.createElement('button');
        closeBtn.className = 'btn btn-secondary';
        closeBtn.textContent = '关闭';
        closeBtn.addEventListener('click', closeModal);
        footer.appendChild(closeBtn);

        if (onConfirm) {
            var confirmBtn = document.createElement('button');
            confirmBtn.className = 'btn btn-primary';
            confirmBtn.textContent = '确认';
            confirmBtn.addEventListener('click', function() {
                closeModal();
                onConfirm();
            });
            footer.appendChild(confirmBtn);
        }

        $('modal').classList.remove('hidden');
    }

    function closeModal() {
        $('modal').classList.add('hidden');
    }

    $('modalClose').addEventListener('click', closeModal);
    $('modal').addEventListener('click', function(e) {
        if (e.target.classList.contains('modal-overlay')) closeModal();
    });

    function initMaskRules() {
        var rules = document.querySelectorAll('#maskRules .rule-item');
        rules.forEach(function(rule) {
            rule.addEventListener('click', function() {
                rules.forEach(function(r) { r.classList.remove('selected'); });
                rule.classList.add('selected');
                currentMaskType = rule.getAttribute('data-mask');
            });
        });

        var firstRule = document.querySelector('#maskRules .rule-item');
        if (firstRule) {
            firstRule.classList.add('selected');
        }

        $('btnMask').addEventListener('click', doMask);
        $('btnMaskClear').addEventListener('click', function() {
            $('maskInput').value = '';
            $('maskResult').classList.add('hidden');
        });
    }

    function doMask() {
        var input = $('maskInput').value.trim();
        if (!input) {
            showToast('请输入要脱敏的内容', 'error');
            return;
        }

        var lines = input.split('\n').filter(function(l) { return l.trim(); });
        if (lines.length < 2) {
            showToast('请至少输入两行（列名 + 数据行）', 'error');
            return;
        }

        var headers = lines[0].split(',').map(function(s) { return s.trim(); });
        var dataItems = [];
        for (var i = 1; i < lines.length; i++) {
            var values = lines[i].split(',');
            var valuesMap = {};
            headers.forEach(function(h, idx) {
                valuesMap[h] = values[idx] ? values[idx].trim() : '';
            });
            dataItems.push({ columns: headers, values: valuesMap });
        }

        var columnConfigs = headers.map(function(h) {
            return { column: h, maskType: currentMaskType };
        });

        var btn = $('btnMask');
        btn.classList.add('loading');
        btn.disabled = true;

        fetch(API_BASE + '/mask', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ data: dataItems, columnConfigs: columnConfigs })
        })
        .then(function(r) { return r.json(); })
        .then(function(resp) {
            btn.classList.remove('loading');
            btn.disabled = false;

            if (resp.code === 0) {
                displayMaskResult(resp.data);
                showToast('脱敏完成', 'success');
            } else {
                showToast('脱敏失败: ' + resp.message, 'error');
            }
        })
        .catch(function(err) {
            btn.classList.remove('loading');
            btn.disabled = false;
            showToast('请求失败: ' + err.message, 'error');
        });
    }

    function displayMaskResult(data) {
        var resultPanel = $('maskResult');
        resultPanel.classList.remove('hidden');

        $('maskStats').innerHTML =
            '<span class="stat-badge stat-total">共 ' + data.totalCount + ' 条</span>' +
            '<span class="stat-badge stat-success">成功 ' + data.successCount + '</span>' +
            '<span class="stat-badge stat-failure">失败 ' + data.failureCount + '</span>' +
            '<span class="stat-badge stat-total">耗时 ' + data.durationMs + 'ms</span>';

        var html = '<div class="table-container"><table class="data-table"><thead><tr>';
        var columns = [];
        if (data.results && data.results.length > 0) {
            columns = Object.keys(data.results[0].masked || {});
            html += '<th>#</th>';
            columns.forEach(function(c) {
                html += '<th>' + c + '</th>';
            });
            html += '<th>状态</th></tr></thead><tbody>';

            data.results.forEach(function(row, idx) {
                html += '<tr>';
                html += '<td>' + (idx + 1) + '</td>';
                columns.forEach(function(c) {
                    html += '<td>' + (row.masked[c] || '-') + '</td>';
                });
                html += '<td>' + (row.success ? '<span class="badge badge-success">成功</span>' : '<span class="badge badge-failed">失败</span>') + '</td>';
                html += '</tr>';
            });
            html += '</tbody></table></div>';
        } else {
            html = '<p style="color:var(--text-muted);text-align:center;">无结果</p>';
        }
        $('maskResultBody').innerHTML = html;
    }

    function initCryptoPage() {
        document.querySelectorAll('input[name="cryptoOp"]').forEach(function(radio) {
            radio.addEventListener('change', function() {
                var val = radio.value;
                var checked = document.querySelector('input[name="cryptoOp"]:checked');
                if (checked) {
                    $('cryptoInputLabel').textContent = val === 'encrypt' ? '明文' : '密文';
                    $('cryptoInput').placeholder = val === 'encrypt' ? '请输入要加密的明文内容' : '请输入要解密的密文内容';
                }
            });
        });

        $('btnCrypto').addEventListener('click', doCrypto);
        $('btnCryptoClear').addEventListener('click', function() {
            $('cryptoInput').value = '';
            $('cryptoResult').classList.add('hidden');
        });
    }

    function doCrypto() {
        var op = document.querySelector('input[name="cryptoOp"]:checked').value;
        var input = $('cryptoInput').value.trim();
        var keyId = $('keySelect').value;
        var algorithm = $('algorithmSelect').value;

        if (!input) {
            showToast('请输入内容', 'error');
            return;
        }
        if (!keyId) {
            showToast('请选择密钥', 'error');
            return;
        }

        var btn = $('btnCrypto');
        btn.classList.add('loading');
        btn.disabled = true;

        var url = op === 'encrypt' ? API_BASE + '/crypto/encrypt' : API_BASE + '/crypto/decrypt';
        var body = op === 'encrypt'
            ? { plaintext: input, keyId: keyId, algorithm: algorithm }
            : { ciphertext: input, keyId: keyId, algorithm: algorithm };

        fetch(url, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(body)
        })
        .then(function(r) { return r.json(); })
        .then(function(resp) {
            btn.classList.remove('loading');
            btn.disabled = false;

            if (resp.code === 0) {
                displayCryptoResult(op, resp.data);
                showToast((op === 'encrypt' ? '加密' : '解密') + '完成', 'success');
            } else {
                showToast('操作失败: ' + resp.message, 'error');
            }
        })
        .catch(function(err) {
            btn.classList.remove('loading');
            btn.disabled = false;
            showToast('请求失败: ' + err.message, 'error');
        });
    }

    function displayCryptoResult(op, data) {
        $('cryptoResult').classList.remove('hidden');
        $('cryptoResultTitle').textContent = op === 'encrypt' ? '加密结果' : '解密结果';

        var value = op === 'encrypt' ? data.ciphertext : data.plaintext;
        var keyEl = op === 'encrypt'
            ? '<div class="form-row"><div class="form-group"><label>密钥 ID</label><p>' + data.keyId + '</p></div><div class="form-group"><label>算法</label><p>' + data.algorithm + '</p></div></div>'
            : '<div class="form-row"><div class="form-group"><label>密钥 ID</label><p>' + data.keyId + '</p></div><div class="form-group"><label>算法</label><p>' + data.algorithm + '</p></div></div>';

        $('cryptoResultBody').innerHTML =
            '<div class="form-row"><div class="form-group"><label>' + (op === 'encrypt' ? '密文' : '明文') + '</label><textarea readonly rows="4" style="font-family:monospace;">' + escapeHtml(value) + '</textarea></div></div>' +
            keyEl;
    }

    function initBatchPage() {
        var uploadArea = $('uploadArea');
        var fileInput = $('fileInput');

        uploadArea.addEventListener('click', function() { fileInput.click(); });

        fileInput.addEventListener('change', function(e) {
            if (e.target.files.length > 0) {
                handleFileUpload(e.target.files[0]);
            }
        });

        uploadArea.addEventListener('dragover', function(e) {
            e.preventDefault();
            uploadArea.classList.add('dragover');
        });

        uploadArea.addEventListener('dragleave', function() {
            uploadArea.classList.remove('dragover');
        });

        uploadArea.addEventListener('drop', function(e) {
            e.preventDefault();
            uploadArea.classList.remove('dragover');
            if (e.dataTransfer.files.length > 0) {
                handleFileUpload(e.dataTransfer.files[0]);
            }
        });

        $('btnPreview').addEventListener('click', previewUploadedFile);
        $('btnNextStep2').addEventListener('click', function() {
            showBatchStep(2);
            buildColumnMappings();
        });

        $('btnBackStep1').addEventListener('click', function() { showBatchStep(1); });
        $('btnBackStep2').addEventListener('click', function() { showBatchStep(2); });
        $('btnNextStep3').addEventListener('click', function() { showBatchStep(3); });

        $('btnAddMapping').addEventListener('click', addMappingRow);

        $('btnStartProcess').addEventListener('click', startBatchProcess);
        $('btnDownload').addEventListener('click', downloadResult);
        $('btnBatchReset').addEventListener('click', resetBatchProcess);
    }

    function handleFileUpload(file) {
        var formData = new FormData();
        formData.append('file', file);

        var uploadArea = $('uploadArea');
        uploadArea.classList.add('hidden');

        fetch(API_BASE + '/batch/upload', {
            method: 'POST',
            body: formData
        })
        .then(function(r) { return r.json(); })
        .then(function(resp) {
            if (resp.code === 0) {
                uploadedFile = resp.data;
                displayFileInfo(resp.data);
                showToast('文件上传成功', 'success');
            } else {
                showToast('上传失败: ' + resp.message, 'error');
                uploadArea.classList.remove('hidden');
            }
        })
        .catch(function(err) {
            showToast('上传失败: ' + err.message, 'error');
            uploadArea.classList.remove('hidden');
        });
    }

    function displayFileInfo(data) {
        $('fileInfo').classList.remove('hidden');
        $('fileName').textContent = data.fileName;
        $('fileSize').textContent = formatFileSize(data.fileSize);
        $('fileFormat').textContent = data.format;
        $('fileRows').textContent = data.rowCount + ' 行';
        $('fileColumns').textContent = (data.columns || []).join(', ') || '-';
    }

    function formatFileSize(bytes) {
        if (bytes < 1024) return bytes + ' B';
        if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
        return (bytes / 1024 / 1024).toFixed(2) + ' MB';
    }

    function previewUploadedFile() {
        if (!uploadedFile) return;

        fetch(API_BASE + '/batch/files/' + uploadedFile.fileId + '/preview?limit=10')
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code === 0) {
                    renderPreviewTable(resp.data);
                    $('filePreview').classList.remove('hidden');
                } else {
                    showToast('预览失败: ' + resp.message, 'error');
                }
            })
            .catch(function(err) {
                showToast('预览失败: ' + err.message, 'error');
            });
    }

    function renderPreviewTable(data) {
        var table = $('previewTable');
        var html = '<thead><tr>';
        (data.columns || []).forEach(function(c) {
            html += '<th>' + c + '</th>';
        });
        html += '</tr></thead><tbody>';
        (data.data || []).forEach(function(row) {
            html += '<tr>';
            row.forEach(function(cell) {
                html += '<td>' + (cell || '') + '</td>';
            });
            html += '</tr>';
        });
        html += '</tbody>';
        table.innerHTML = html;
    }

    function showBatchStep(step) {
        var step1 = $('batchStep1');
        var step2 = $('batchStep2');
        var step3 = $('batchStep3');
        var step4 = $('batchStep4');

        step1.classList.add('hidden');
        step2.classList.add('hidden');
        step3.classList.add('hidden');
        step4.classList.add('hidden');

        var steps = [step1, step2, step3, step4];
        steps[step - 1].classList.remove('hidden');

        document.querySelectorAll('.batch-steps .step').forEach(function(s, idx) {
            s.classList.remove('active', 'completed');
            if (idx + 1 === step) {
                s.classList.add('active');
            } else if (idx + 1 < step) {
                s.classList.add('completed');
            }
        });
    }

    function buildColumnMappings() {
        if (!uploadedFile) return;
        var container = $('columnMappings');
        container.innerHTML = '';

        var columns = uploadedFile.columns || [];
        columns.forEach(function(col) {
            addMappingRow(col);
        });
    }

    function addMappingRow(column) {
        var container = $('columnMappings');
        var row = document.createElement('div');
        row.className = 'mapping-item';

        var colLabel = document.createElement('span');
        colLabel.textContent = (column || '新列');
        colLabel.style.minWidth = '100px';
        colLabel.style.fontWeight = '500';
        row.appendChild(colLabel);

        var opSelect = document.createElement('select');
        opSelect.innerHTML =
            '<option value="mask">脱敏</option>' +
            '<option value="encrypt">加密</option>';
        row.appendChild(opSelect);

        var maskSelect = document.createElement('select');
        maskSelect.innerHTML =
            '<option value="phone">手机号</option>' +
            '<option value="idcard">身份证</option>' +
            '<option value="email">邮箱</option>' +
            '<option value="bankcard">银行卡</option>' +
            '<option value="name">姓名</option>' +
            '<option value="address">地址</option>' +
            '<option value="ip">IP地址</option>' +
            '<option value="password">密码</option>' +
            '<option value="generic">通用</option>';
        row.appendChild(maskSelect);

        opSelect.addEventListener('change', function() {
            if (opSelect.value === 'encrypt') {
                maskSelect.style.display = 'none';
            } else {
                maskSelect.style.display = '';
            }
        });

        var removeBtn = document.createElement('button');
        removeBtn.className = 'btn-remove-mapping';
        removeBtn.textContent = '×';
        removeBtn.addEventListener('click', function() {
            row.remove();
        });
        row.appendChild(removeBtn);

        container.appendChild(row);
    }

    function startBatchProcess() {
        if (!uploadedFile) return;

        var opType = $('batchOpType').value;
        var outputFormat = $('batchOutputFormat').value;
        var skipError = $('skipError').checked;

        var mappings = [];
        document.querySelectorAll('#columnMappings .mapping-item').forEach(function(row) {
            var colLabel = row.querySelector('span').textContent.trim();
            var opSel = row.querySelector('select');
            var maskSel = row.querySelectorAll('select')[1];

            var mapping = {
                sourceColumn: colLabel,
                operationType: opSel.value,
                enabled: true
            };

            if (opSel.value === 'mask') {
                mapping.maskType = maskSel.value;
            } else {
                mapping.keyId = $('keySelect').value;
            }
            mappings.push(mapping);
        });

        if (mappings.length === 0) {
            showToast('请至少配置一个列映射', 'error');
            return;
        }

        showBatchStep(4);
        var statusEl = $('jobStatus');
        statusEl.className = 'job-status processing';
        statusEl.textContent = '正在创建任务...';

        $('jobProgress').classList.remove('hidden');

        fetch(API_BASE + '/batch/process', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                fileId: uploadedFile.fileId,
                fileName: uploadedFile.fileName,
                columnMappings: mappings,
                operationType: opType,
                outputFormat: outputFormat,
                skipError: skipError
            })
        })
        .then(function(r) { return r.json(); })
        .then(function(resp) {
            if (resp.code === 0) {
                currentJobId = resp.data.jobId;
                statusEl.textContent = '任务已创建，正在处理...';
                pollJobStatus();
            } else {
                statusEl.className = 'job-status failed';
                statusEl.textContent = '任务创建失败: ' + resp.message;
                $('jobProgress').classList.add('hidden');
            }
        })
        .catch(function(err) {
            statusEl.className = 'job-status failed';
            statusEl.textContent = '请求失败: ' + err.message;
            $('jobProgress').classList.add('hidden');
        });
    }

    function pollJobStatus() {
        if (!currentJobId) return;

        fetch(API_BASE + '/batch/jobs/' + currentJobId)
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code !== 0) {
                    showToast('获取任务状态失败', 'error');
                    return;
                }

                var data = resp.data;
                var statusEl = $('jobStatus');
                var statusMap = {
                    pending: { cls: 'pending', text: '等待处理...' },
                    processing: { cls: 'processing', text: '处理中...' },
                    completed: { cls: 'completed', text: '处理完成！' },
                    failed: { cls: 'failed', text: '处理失败' }
                };

                var st = statusMap[data.status] || statusMap.pending;
                statusEl.className = 'job-status ' + st.cls;
                statusEl.textContent = st.text;

                var progress = Math.round((data.currentRow / Math.max(data.totalRows, 1)) * 100);
                $('progressFill').style.width = progress + '%';
                $('progressText').textContent = progress + '% (' + data.currentRow + '/' + data.totalRows + ')';

                if (data.status === 'completed') {
                    $('progressFill').style.width = '100%';
                    $('progressText').textContent = '100%';
                    showJobResult(data);
                } else if (data.status === 'failed') {
                    $('progressFill').style.width = '0%';
                    $('jobResult').classList.remove('hidden');
                    $('jobResult').innerHTML = '<h3>处理失败</h3><p style="color:var(--danger)">' + (data.errorMessage || '未知错误') + '</p>';
                } else {
                    setTimeout(pollJobStatus, 1500);
                }
            })
            .catch(function() {
                setTimeout(pollJobStatus, 3000);
            });
    }

    function showJobResult(data) {
        var resultEl = $('jobResult');
        resultEl.classList.remove('hidden');
        resultEl.innerHTML = '<h3>处理完成</h3>' +
            '<div class="job-stats">' +
            '<div class="job-stat-item"><div class="job-stat-value">' + data.statistics.totalRows + '</div><div class="job-stat-label">总行数</div></div>' +
            '<div class="job-stat-item"><div class="job-stat-value" style="color:var(--success)">' + data.statistics.successRows + '</div><div class="job-stat-label">成功</div></div>' +
            '<div class="job-stat-item"><div class="job-stat-value" style="color:var(--danger)">' + data.statistics.failedRows + '</div><div class="job-stat-label">失败</div></div>' +
            '<div class="job-stat-item"><div class="job-stat-value" style="color:var(--warning)">' + data.statistics.skippedRows + '</div><div class="job-stat-label">跳过</div></div>' +
            '</div>' +
            '<div class="form-actions">' +
            '<button id="btnDownload" class="btn btn-primary">下载结果文件</button>' +
            '<button id="btnBatchReset" class="btn btn-secondary">重新开始</button>' +
            '</div>';

        $('btnDownload').addEventListener('click', downloadResult);
        $('btnBatchReset').addEventListener('click', resetBatchProcess);
    }

    function downloadResult() {
        if (!currentJobId) return;
        window.open(API_BASE + '/batch/files/' + currentJobId + '/download', '_blank');
    }

    function resetBatchProcess() {
        uploadedFile = null;
        currentJobId = null;
        $('fileInfo').classList.add('hidden');
        $('filePreview').classList.add('hidden');
        $('uploadArea').classList.remove('hidden');
        $('jobResult').classList.add('hidden');
        $('jobProgress').classList.add('hidden');
        $('jobStatus').className = 'job-status';
        $('columnMappings').innerHTML = '';
        showBatchStep(1);
        showToast('已重置', 'info');
    }

    function initKeyPage() {
        $('btnGenerateKey').addEventListener('click', function() {
            $('keyForm').classList.toggle('hidden');
        });
        $('btnKeyCancel').addEventListener('click', function() {
            $('keyForm').classList.add('hidden');
        });
        $('btnKeySubmit').addEventListener('click', generateKey);
        $('btnRefreshKeys').addEventListener('click', loadKeys);
    }

    function generateKey() {
        var algorithm = $('keyAlgorithm').value;
        var description = $('keyDesc').value;
        var tag = $('keyTag').value;

        fetch(API_BASE + '/crypto/keys', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                algorithm: algorithm,
                description: description,
                tag: tag
            })
        })
        .then(function(r) { return r.json(); })
        .then(function(resp) {
            if (resp.code === 0) {
                showToast('密钥生成成功', 'success');
                $('keyForm').classList.add('hidden');
                $('keyDesc').value = '';
                $('keyTag').value = '';
                loadKeys();
                loadKeysIntoSelect();
            } else {
                showToast('生成失败: ' + resp.message, 'error');
            }
        })
        .catch(function(err) {
            showToast('请求失败: ' + err.message, 'error');
        });
    }

    function loadKeys() {
        fetch(API_BASE + '/crypto/keys?pageSize=100')
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                var tbody = $('keyTableBody');
                if (resp.code !== 0) {
                    tbody.innerHTML = '<tr><td colspan="6" class="empty-row">加载失败: ' + resp.message + '</td></tr>';
                    return;
                }

                var list = resp.data.list || [];
                if (list.length === 0) {
                    tbody.innerHTML = '<tr><td colspan="6" class="empty-row">暂无密钥，点击"生成新密钥"创建</td></tr>';
                    return;
                }

                var html = '';
                list.forEach(function(key) {
                    var statusBadge = getKeyStatusBadge(key.status);
                    html += '<tr>' +
                        '<td class="log-id">' + escapeHtml(key.keyId) + '</td>' +
                        '<td>' + escapeHtml(key.algorithm) + '</td>' +
                        '<td>' + escapeHtml(key.description || '-') + '</td>' +
                        '<td>' + statusBadge + '</td>' +
                        '<td>' + formatDate(key.createdAt) + '</td>' +
                        '<td>' +
                        '<button class="log-detail-btn" data-action="rotate" data-id="' + key.keyId + '">轮换</button> ' +
                        '<button class="log-detail-btn" data-action="delete" data-id="' + key.keyId + '" style="background:var(--danger-light);color:var(--danger)">删除</button>' +
                        '</td>' +
                        '</tr>';
                });
                tbody.innerHTML = html;

                tbody.querySelectorAll('[data-action]').forEach(function(btn) {
                    btn.addEventListener('click', function() {
                        var action = btn.getAttribute('data-action');
                        var keyId = btn.getAttribute('data-id');
                        if (action === 'rotate') rotateKey(keyId);
                        else if (action === 'delete') deleteKey(keyId);
                    });
                });
            })
            .catch(function(err) {
                $('keyTableBody').innerHTML = '<tr><td colspan="6" class="empty-row">加载失败: ' + err.message + '</td></tr>';
            });
    }

    function loadKeysIntoSelect() {
        fetch(API_BASE + '/crypto/keys?pageSize=100')
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                var select = $('keySelect');
                if (resp.code !== 0) {
                    select.innerHTML = '<option value="">加载失败</option>';
                    return;
                }
                var list = resp.data.list || [];
                select.innerHTML = '<option value="">-- 请选择密钥 --</option>';
                list.forEach(function(key) {
                    var label = key.keyId + ' (' + key.algorithm + ')' + (key.description ? ' - ' + key.description : '');
                    var opt = document.createElement('option');
                    opt.value = key.keyId;
                    opt.textContent = label;
                    select.appendChild(opt);
                });
            })
            .catch(function() {});
    }

    function getKeyStatusBadge(status) {
        var map = {
            active: '<span class="badge badge-active">活跃</span>',
            inactive: '<span class="badge badge-inactive">未激活</span>',
            expired: '<span class="badge badge-expired">已过期</span>',
            revoked: '<span class="badge badge-failed">已吊销</span>'
        };
        return map[status] || '<span class="badge badge-inactive">' + (status || '未知') + '</span>';
    }

    function rotateKey(keyId) {
        showModal('轮换密钥', '确定要轮换密钥 <code>' + escapeHtml(keyId) + '</code> 吗？轮换后将生成新密钥，旧密钥将被标记为未激活。', function() {
            fetch(API_BASE + '/crypto/keys/' + encodeURIComponent(keyId) + '/rotate', {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({})
            })
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code === 0) {
                    showToast('密钥轮换成功', 'success');
                    loadKeys();
                    loadKeysIntoSelect();
                } else {
                    showToast('轮换失败: ' + resp.message, 'error');
                }
            })
            .catch(function(err) {
                showToast('请求失败: ' + err.message, 'error');
            });
        });
    }

    function deleteKey(keyId) {
        showModal('删除密钥', '确定要删除密钥 <code>' + escapeHtml(keyId) + '</code> 吗？此操作不可恢复！', function() {
            fetch(API_BASE + '/crypto/keys/' + encodeURIComponent(keyId), {
                method: 'DELETE'
            })
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code === 0) {
                    showToast('密钥已删除', 'success');
                    loadKeys();
                    loadKeysIntoSelect();
                } else {
                    showToast('删除失败: ' + resp.message, 'error');
                }
            })
            .catch(function(err) {
                showToast('请求失败: ' + err.message, 'error');
            });
        });
    }

    function initLogPage() {
        $('btnSearchLogs').addEventListener('click', function() {
            logCurrentPage = 1;
            loadLogs();
        });
        $('btnExportLogs').addEventListener('click', exportLogs);
        $('logPageSize').addEventListener('change', function() {
            logCurrentPageSize = parseInt($('logPageSize').value, 10);
            logCurrentPage = 1;
            loadLogs();
        });
    }

    function loadLogs() {
        var type = $('logFilterType').value;
        var status = $('logFilterStatus').value;
        var url = API_BASE + '/logs?page=' + logCurrentPage + '&pageSize=' + logCurrentPageSize;
        if (type) url += '&operationType=' + encodeURIComponent(type);
        if (status) url += '&status=' + encodeURIComponent(status);

        fetch(url)
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                var tbody = $('logTableBody');
                if (resp.code !== 0) {
                    tbody.innerHTML = '<tr><td colspan="7" class="empty-row">加载失败: ' + resp.message + '</td></tr>';
                    return;
                }

                var list = resp.data.list || [];
                if (list.length === 0) {
                    tbody.innerHTML = '<tr><td colspan="7" class="empty-row">暂无日志记录</td></tr>';
                    $('logPagination').innerHTML = '';
                    return;
                }

                var html = '';
                list.forEach(function(log) {
                    var statusBadge = getLogStatusBadge(log.status);
                    html += '<tr>' +
                        '<td class="log-time">' + formatDate(log.timestamp) + '</td>' +
                        '<td>' + escapeHtml(log.operationName || log.operationType) + '</td>' +
                        '<td>' + escapeHtml(log.operationType) + '</td>' +
                        '<td>' + statusBadge + '</td>' +
                        '<td>' + log.recordCount + '</td>' +
                        '<td>' + log.duration + '</td>' +
                        '<td><button class="log-detail-btn" data-log-id="' + log.id + '">详情</button></td>' +
                        '</tr>';
                });
                tbody.innerHTML = html;

                tbody.querySelectorAll('[data-log-id]').forEach(function(btn) {
                    btn.addEventListener('click', function() {
                        showLogDetail(btn.getAttribute('data-log-id'));
                    });
                });

                var total = resp.data.total || 0;
                renderPagination(total);
            })
            .catch(function(err) {
                $('logTableBody').innerHTML = '<tr><td colspan="7" class="empty-row">加载失败: ' + err.message + '</td></tr>';
            });
    }

    function getLogStatusBadge(status) {
        var map = {
            success: '<span class="badge badge-success">成功</span>',
            failed: '<span class="badge badge-failed">失败</span>',
            partial: '<span class="badge badge-partial">部分成功</span>',
            started: '<span class="badge badge-pending">进行中</span>',
            cancelled: '<span class="badge badge-pending">已取消</span>'
        };
        return map[status] || '<span class="badge badge-pending">' + (status || '未知') + '</span>';
    }

    function renderPagination(total) {
        var totalPages = Math.max(1, Math.ceil(total / logCurrentPageSize));
        var current = logCurrentPage;
        var container = $('logPagination');
        container.innerHTML = '';

        var prevBtn = document.createElement('button');
        prevBtn.textContent = '上一页';
        prevBtn.disabled = current <= 1;
        prevBtn.addEventListener('click', function() {
            logCurrentPage--;
            loadLogs();
        });
        container.appendChild(prevBtn);

        for (var i = Math.max(1, current - 2); i <= Math.min(totalPages, current + 2); i++) {
            (function(pageNum) {
                var btn = document.createElement('button');
                btn.textContent = pageNum;
                if (pageNum === current) btn.classList.add('active');
                btn.addEventListener('click', function() {
                    logCurrentPage = pageNum;
                    loadLogs();
                });
                container.appendChild(btn);
            })(i);
        }

        var nextBtn = document.createElement('button');
        nextBtn.textContent = '下一页';
        nextBtn.disabled = current >= totalPages;
        nextBtn.addEventListener('click', function() {
            logCurrentPage++;
            loadLogs();
        });
        container.appendChild(nextBtn);
    }

    function showLogDetail(logId) {
        fetch(API_BASE + '/logs/' + encodeURIComponent(logId))
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code !== 0) {
                    showToast('加载日志详情失败', 'error');
                    return;
                }
                var log = resp.data;
                var html = '<div style="font-size:13px;line-height:1.8;">' +
                    '<p><strong>日志 ID:</strong> ' + escapeHtml(log.id) + '</p>' +
                    '<p><strong>操作类型:</strong> ' + escapeHtml(log.operationType) + '</p>' +
                    '<p><strong>操作名称:</strong> ' + escapeHtml(log.operationName) + '</p>' +
                    '<p><strong>状态:</strong> ' + escapeHtml(log.status) + '</p>' +
                    '<p><strong>记录数:</strong> ' + log.recordCount + '</p>' +
                    '<p><strong>耗时:</strong> ' + log.duration + '</p>' +
                    '<p><strong>时间:</strong> ' + formatDate(log.timestamp) + '</p>' +
                    (log.errorMessage ? '<p style="color:var(--danger)"><strong>错误信息:</strong> ' + escapeHtml(log.errorMessage) + '</p>' : '') +
                    (log.details ? '<div><strong>详情:</strong><pre style="background:var(--bg-secondary);padding:8px;border-radius:4px;overflow:auto;font-size:12px;">' + escapeHtml(JSON.stringify(log.details, null, 2)) + '</pre></div>' : '') +
                    '</div>';

                showModal('日志详情', html);
            })
            .catch(function(err) {
                showToast('请求失败: ' + err.message, 'error');
            });
    }

    function exportLogs() {
        var type = $('logFilterType').value;
        var status = $('logFilterStatus').value;
        var url = API_BASE + '/logs/export?format=json';
        if (type) url += '&operationType=' + encodeURIComponent(type);
        if (status) url += '&status=' + encodeURIComponent(status);
        window.open(url, '_blank');
    }

    function initHealthPage() {
        $('btnHealthCheck').addEventListener('click', checkHealth);
        $('btnReadyCheck').addEventListener('click', checkReady);
    }

    function checkHealth() {
        fetch(API_BASE + '/health')
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code === 0) {
                    var data = resp.data;
                    var statusEl = $('healthStatus');
                    var iconEl = $('healthIcon');
                    if (data.status === 'ok') {
                        statusEl.textContent = '运行正常';
                        iconEl.textContent = '💚';
                    } else {
                        statusEl.textContent = '状态异常';
                        iconEl.textContent = '⚠️';
                    }
                    $('healthDetail').textContent = '版本 ' + data.version;
                    $('healthUptime').textContent = data.uptime;
                    $('healthEncryption').textContent = data.encryptionOk ? '正常' : '异常';
                    $('healthStorage').textContent = data.storageOk ? '正常' : '异常';

                    var details = data.details || {};
                    var detailsHtml = '<h4>系统详情</h4>' +
                        '<div>Go 版本: ' + escapeHtml(details.go_version || '-') + '</div>' +
                        '<div>Goroutines: ' + (details.goroutines || '-') + '</div>' +
                        '<div>内存分配: ' + escapeHtml(details.memory_alloc || '-') + '</div>' +
                        '<div>CPU 核心: ' + (details.cpu_count || '-') + '</div>';
                    $('healthDetails').innerHTML = detailsHtml;
                } else {
                    showToast('健康检查失败', 'error');
                }
            })
            .catch(function(err) {
                $('healthStatus').textContent = '无法连接';
                $('healthIcon').textContent = '❌';
                showToast('请求失败: ' + err.message, 'error');
            });
    }

    function checkReady() {
        fetch(API_BASE + '/health/ready')
            .then(function(r) { return r.json(); })
            .then(function(resp) {
                if (resp.code === 0) {
                    var data = resp.data;
                    var checks = data.checks || {};
                    var html = '<div style="font-size:13px;line-height:1.8;">' +
                        '<p><strong>就绪状态:</strong> ' + escapeHtml(data.status) + '</p>' +
                        '<p><strong>版本:</strong> ' + escapeHtml(data.version) + '</p>' +
                        '<div><strong>检查项:</strong></div>';
                    Object.keys(checks).forEach(function(k) {
                        html += '<div>· ' + escapeHtml(k) + ': ' + escapeHtml(checks[k]) + '</div>';
                    });
                    html += '</div>';
                    $('readyResult').innerHTML = html;
                    showToast('就绪检查完成', 'success');
                } else {
                    showToast('就绪检查失败', 'error');
                }
            })
            .catch(function(err) {
                showToast('请求失败: ' + err.message, 'error');
            });
    }

    function setupAutoRefresh() {
        if (logAutoRefreshTimer) clearInterval(logAutoRefreshTimer);
        logAutoRefreshTimer = setInterval(function() {
            var logsTab = document.getElementById('tab-logs');
            if (logsTab && logsTab.classList.contains('active')) {
                loadLogs();
            }
        }, 15000);

        if (keyAutoRefreshTimer) clearInterval(keyAutoRefreshTimer);
        keyAutoRefreshTimer = setInterval(function() {
            var keysTab = document.getElementById('tab-keys');
            if (keysTab && keysTab.classList.contains('active')) {
                loadKeys();
            }
        }, 30000);
    }

    function formatDate(dateStr) {
        if (!dateStr) return '-';
        var d = new Date(dateStr);
        if (isNaN(d.getTime())) return dateStr;
        var pad = function(n) { return n < 10 ? '0' + n : '' + n; };
        return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) +
            ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes()) + ':' + pad(d.getSeconds());
    }

    function escapeHtml(text) {
        if (!text) return '';
        var div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML;
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', init);
    } else {
        init();
    }
})();