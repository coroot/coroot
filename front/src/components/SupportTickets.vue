<template>
    <div>
        <v-simple-table dense>
            <thead>
                <tr>
                    <th>Created</th>
                    <th v-if="!hideApp">Application</th>
                    <th style="width: 100%">Subject</th>
                    <th>Status</th>
                    <th>Ticket</th>
                    <th style="width: 1%"></th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="t in tickets" :key="t.id">
                    <td class="text-no-wrap">{{ $format.date(t.created_at, '{MMM} {DD}, {HH}:{mm}') }}</td>
                    <td v-if="!hideApp" class="text-no-wrap">
                        <router-link :to="appLink(t)">{{ $utils.appId(t.application_id).name }}</router-link>
                    </td>
                    <td>{{ t.title }}</td>
                    <td class="text-no-wrap">
                        <template v-if="t.status === 'created'"><v-icon small color="green">mdi-check</v-icon> created</template>
                        <v-tooltip v-else-if="t.status === 'failed'" bottom max-width="400">
                            <template #activator="{ on }">
                                <span v-on="on"><v-icon small color="red">mdi-alert-circle-outline</v-icon> failed</span>
                            </template>
                            {{ t.error }}
                        </v-tooltip>
                        <v-tooltip v-else bottom max-width="400" :disabled="!t.error">
                            <template #activator="{ on }">
                                <span v-on="on">
                                    <v-progress-circular indeterminate size="14" width="2" color="primary" />
                                    {{ progress(t) }}
                                </span>
                            </template>
                            Attempt {{ t.attempts }} failed: {{ t.error }}
                        </v-tooltip>
                    </td>
                    <td class="text-no-wrap">
                        <a v-if="$utils.isHttpUrl(t.portal_ticket_url)" :href="t.portal_ticket_url" target="_blank">{{ t.portal_ticket_id }}</a>
                        <template v-else>{{ t.portal_ticket_id || '—' }}</template>
                    </td>
                    <td class="text-no-wrap">
                        <v-btn v-if="!inProgress(t) && t.deletable" icon small :loading="busy === t.id" @click="del(t)" title="Delete">
                            <v-icon small>mdi-trash-can-outline</v-icon>
                        </v-btn>
                    </td>
                </tr>
                <tr v-if="!tickets.length">
                    <td :colspan="hideApp ? 5 : 6" class="grey--text text-center">No tickets yet</td>
                </tr>
            </tbody>
        </v-simple-table>
        <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text class="mt-3 mb-0">
            {{ error }}
        </v-alert>
    </div>
</template>

<script>
export default {
    props: {
        tickets: Array,
        hideApp: Boolean,
    },

    data() {
        return {
            busy: '',
            error: '',
        };
    },

    methods: {
        inProgress(t) {
            return ['pending', 'sending'].includes(t.status);
        },
        progress(t) {
            if (t.error) {
                return 'retrying';
            }
            return t.status === 'sending' ? 'sending' : 'queued';
        },
        appLink(t) {
            return {
                name: 'overview',
                params: { view: 'applications', id: t.application_id },
                query: { from: t.from, to: t.to },
            };
        },
        del(t) {
            this.busy = t.id;
            this.error = '';
            this.$api.delSupportTicket(t.id, (data, error) => {
                this.busy = '';
                if (error) {
                    this.error = error;
                    return;
                }
                this.$emit('change');
            });
        },
    },
};
</script>
