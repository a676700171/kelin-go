(function(){
  var root=document.querySelector('.native-user-read');
  if(!root)return;
  var form=root.querySelector('#form1');
  if(!form)return;
  var command=form.elements.namedItem('CommandType');
  var selection=form.elements.namedItem('hidHangBiaoShis');
  var csrf=form.elements.namedItem('csrf');
  if(!command||!selection||!csrf)return;
  var readAction=form.getAttribute('action');
  window.addEventListener('pageshow',function(){
    form.setAttribute('method','get');form.setAttribute('action',readAction);
    command.value='';selection.value='';csrf.value=csrf.defaultValue;
    command.disabled=true;selection.disabled=true;csrf.disabled=true;
  });
  var button=root.querySelector('#Button2[data-user-delete-token]');
  if(!button)return;
  button.addEventListener('click',function(){
    var token=button.getAttribute('data-user-delete-token');
    if(button.disabled||!token)return;
    var chosen=Array.prototype.slice.call(form.querySelectorAll('input[name="chkSelect"]')).filter(function(row){return row.checked;});
    if(!chosen.length){window.alert('\u8bf7\u9009\u62e9\u5220\u9664\u9879\uff01');return;}
    if(!window.confirm('\u8bf7\u786e\u8ba4\u5220\u9664\uff0c\u5426\u5219\u9009\u62e9\u53d6\u6d88?'))return;
    // This command has a distinct one-use capability; never reuse the lock handler.
    selection.value=chosen.map(function(row){return row.value;}).join(',');
    command.value='UserDelAllPeople';csrf.value=token;
    command.disabled=false;selection.disabled=false;csrf.disabled=false;
    form.setAttribute('method','post');form.setAttribute('action','/admin/usermanage.html');
    HTMLFormElement.prototype.submit.call(form);
  });
})();
